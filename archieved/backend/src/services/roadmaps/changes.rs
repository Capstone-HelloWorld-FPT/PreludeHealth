//! Stopping exercises when the patient's condition changes, and starting again.

use std::collections::HashMap;

use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;

use super::approval::require_examination;
use crate::models::{
    Account, ClinicalRecord, Condition, ExerciseLock, ItemGroup, LockReason, RoadmapItem, RoadmapVersion,
    RoadmapVersionStatus,
};
use crate::port::caregivers::CaregiverGroup;
use crate::port::examinations::Examinations;
use crate::port::exercise_fit::{ExerciseFits, FitGroup};
use crate::services::audit::Entry;
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::refusal::Refusal;
use crate::services::settings::number_if_set;

pub async fn pause(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    version_id: Uuid,
    reason: String,
) -> laravel::Result<RoadmapVersion> {
    db::transaction(async |_| {
        case.lock().await?;
        let version = require_approved(version_id).await?;
        if version.paused_at.is_some() {
            return Ok(version);
        }

        let version = stop(case, version, &reason, None).await?;
        actor
            .entry(account, "ROADMAP_PAUSED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("roadmap_version", version.id)
            .record()
            .await?;

        Ok(version)
    })
    .await
}

/// Only after the main doctor examined the patient again and found them fit.
pub async fn resume(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    version_id: Uuid,
) -> laravel::Result<RoadmapVersion> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut version = require_approved(version_id).await?;
        if version.paused_at.is_none() {
            return Ok(version);
        }

        let examination = require_examination(case.episode.id).await?;
        if let Some(pausing) = version.paused_by_record_id {
            let is_by_main_doctor = ClinicalRecord::find(examination.id)
                .await?
                .is_some_and(|it| it.created_by == account.id);
            if examination.id == pausing || !is_by_main_doctor {
                return Err(Refusal::new(
                    "not_outpatient_fit",
                    "The main doctor must examine the patient again after a suspected new stroke.",
                )
                .into());
            }
        }

        version
            .update()
            .paused_at(None::<laravel::time::Timestamp>)
            .pause_reason(None::<String>)
            .paused_by_record_id(None::<Uuid>)
            .await?;
        actor
            .entry(account, "ROADMAP_RESUMED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("roadmap_version", version.id)
            .record()
            .await?;
        tell_treating_side(case, "roadmap.resumed", "Lộ trình được mở lại. Mở ứng dụng để xem.").await?;

        Ok(version)
    })
    .await
}

/// The doctor looked again and keeps the roadmap as it is.
pub async fn keep(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    version_id: Uuid,
    note: String,
) -> laravel::Result<RoadmapVersion> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut version = require_approved(version_id).await?;
        if version.needs_review_at.is_none() {
            return Ok(version);
        }

        version
            .update()
            .needs_review_at(None::<laravel::time::Timestamp>)
            .review_note(note)
            .reviewed_at(laravel::now())
            .await?;
        actor
            .entry(account, "ROADMAP_REVIEWED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("roadmap_version", version.id)
            .record()
            .await?;

        Ok(version)
    })
    .await
}

/// Another flow stops the roadmap, such as a hospital stay.
pub async fn pause_episode(episode_id: Uuid, reason: &str) -> laravel::Result<()> {
    let Some(version) = super::approved_version(episode_id).await? else {
        return Ok(());
    };
    if version.paused_at.is_some() {
        return Ok(());
    }

    let case = Case::load(episode_id).await?;
    let version = stop(&case, version, reason, None).await?;
    log_pause(&case, &version).await;

    Ok(())
}

pub async fn ask_for_review(episode_id: Uuid, reason: &str) -> laravel::Result<()> {
    let Some(mut version) = super::approved_version(episode_id).await? else {
        return Ok(());
    };
    update!(version {
        needs_review_at: laravel::now(),
        review_reason: reason,
    })
    .await?;

    if let Some(doctor) = crate::services::cases::main_doctor_id(episode_id).await? {
        let news = notice(
            "roadmap.review_needed",
            "Cần xem lại lộ trình",
            "Có một lộ trình cần bác sĩ xem lại. Mở ứng dụng để xem.",
        );
        notify::account(doctor, &news).await?;
    }

    Ok(())
}

/// Checks the running roadmap against a new examination version. Joins the caller's transaction. It only ever locks:
/// opening an exercise again takes a new version approved by the main doctor.
pub async fn recheck(episode_id: Uuid) -> laravel::Result<()> {
    let mut case = Case::load(episode_id).await?;
    case.lock().await?;
    outdate_drafts(&case).await?;

    let examination = laravel::resolve::<dyn Examinations>().await?.latest(episode_id).await?;
    let (Some(examination), Some(version)) = (examination, super::approved_version(episode_id).await?) else {
        return Ok(());
    };

    if examination.is_new_stroke_suspected {
        // A roadmap somebody paused for another reason now also waits for the new examination...
        let was_running = version.paused_at.is_none();
        let version = stop(&case, version, "Nghi đột quỵ mới", Some(examination.id)).await?;
        if was_running {
            log_pause(&case, &version).await;
        }
        return Ok(());
    }

    lock_unfit_exercises(&case, &version, examination.id).await?;
    suggest_pause_when_worse(episode_id).await
}

async fn require_approved(version_id: Uuid) -> laravel::Result<RoadmapVersion> {
    let version = RoadmapVersion::find_or_fail(version_id).await?;
    if version.status != RoadmapVersionStatus::Approved {
        return Err(Refusal::new("wrong_state", "This version isn't the one in use.").into());
    }

    Ok(version)
}

async fn stop(
    case: &Case,
    mut version: RoadmapVersion,
    reason: &str,
    examination_id: Option<Uuid>,
) -> laravel::Result<RoadmapVersion> {
    let paused_at = version.paused_at.unwrap_or_else(|| laravel::now().into());
    update!(version {
        paused_at: paused_at,
        pause_reason: reason,
        paused_by_record_id: examination_id,
    })
    .await?;

    let text = "Lộ trình đang tạm dừng, hãy ngừng tập. Mở ứng dụng để xem.";
    tell_treating_side(case, "roadmap.paused", text).await?;

    Ok(version)
}

async fn log_pause(case: &Case, version: &RoadmapVersion) {
    Entry::by_system("system", "ROADMAP_PAUSED")
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("roadmap_version", version.id)
        .record_urgent()
        .await;
}

async fn outdate_drafts(case: &Case) -> laravel::Result<()> {
    let drafts = RoadmapVersion::query()
        .filter(RoadmapVersion::episode_id.eq(case.episode.id))
        .filter(RoadmapVersion::status.eq(RoadmapVersionStatus::Draft))
        .get()
        .await?;

    for mut draft in drafts {
        update!(draft {
            status: RoadmapVersionStatus::Outdated,
        })
        .await?;
        Entry::by_system("system", "DRAFT_DISCARDED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("roadmap_version", draft.id)
            .record()
            .await?;
    }

    Ok(())
}

async fn lock_unfit_exercises(case: &Case, version: &RoadmapVersion, examination_id: Uuid) -> laravel::Result<()> {
    let groups: HashMap<Uuid, FitGroup> = laravel::resolve::<dyn ExerciseFits>()
        .await?
        .for_examination(examination_id)
        .await?
        .into_iter()
        .map(|fit| (fit.technique_id, fit.group))
        .collect();
    let items = RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(version.id))
        .get()
        .await?;
    let mut has_new_lock = false;
    let mut lacks_data = false;

    for item in items {
        let reason = match item.technique_id.and_then(|id| groups.get(&id)) {
            Some(FitGroup::Locked) => LockReason::Contraindicated,
            Some(FitGroup::NotYet) => LockReason::NotYet,
            Some(FitGroup::Caution) if item.fit_group != Some(ItemGroup::Caution) => LockReason::Caution,
            Some(FitGroup::Suitable | FitGroup::Caution) => continue,
            Some(FitGroup::MissingData) | None => {
                lacks_data = true;
                continue;
            }
        };
        has_new_lock |= lock(case, &item, reason, examination_id).await?;
    }

    if has_new_lock {
        let text = "Có bài tập phải dừng, các bài khác vẫn tập. Mở ứng dụng để xem.";
        tell_treating_side(case, "roadmap.exercise_locked", text).await?;
    }
    if has_new_lock || lacks_data {
        ask_for_review(case.episode.id, "Hồ sơ khám mới làm đổi nhóm của bài tập").await?;
    }

    Ok(())
}

/// Returns false when the exercise was already locked for this reason.
async fn lock(case: &Case, item: &RoadmapItem, reason: LockReason, examination_id: Uuid) -> laravel::Result<bool> {
    let is_locked = ExerciseLock::query()
        .filter(ExerciseLock::roadmap_item_id.eq(item.id) & ExerciseLock::reason.eq(reason))
        .filter(ExerciseLock::unlocked_at.is_null())
        .exists()
        .await?;
    if is_locked {
        return Ok(false);
    }

    create!(ExerciseLock {
        patient_id: case.patient.id,
        roadmap_item_id: item.id,
        reason: reason,
        clinical_record_id: examination_id,
        is_home_only: reason == LockReason::Caution,
        locked_at: laravel::now(),
    })
    .await?;
    Entry::by_system("system", "EXERCISE_LOCKED")
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("roadmap_item", item.id)
        .record_urgent()
        .await;

    Ok(true)
}

/// Compares the last two Barthel scores. It only suggests: the doctor decides and says why.
async fn suggest_pause_when_worse(episode_id: Uuid) -> laravel::Result<()> {
    let Some(threshold) = number_if_set("barthel_worsening_points").await? else {
        return Ok(());
    };
    let scores: Vec<i64> = Condition::query()
        .filter(Condition::episode_id.eq(episode_id) & Condition::barthel.is_not_null())
        .order_by(Condition::recorded_at.desc())
        .limit(2)
        .get()
        .await?
        .into_iter()
        .filter_map(|it| it.barthel.map(i64::from))
        .collect();

    if let [latest, previous] = scores[..]
        && previous - latest >= threshold
    {
        ask_for_review(episode_id, "Điểm giảm so với lần trước, cân nhắc tạm dừng").await?;
    }

    Ok(())
}

async fn tell_treating_side(case: &Case, kind: &'static str, text: &str) -> laravel::Result<()> {
    let news = notice(kind, "Lộ trình thay đổi", text);
    let mut staff = case.therapist_ids().await?;
    staff.extend(case.main_doctor_id().await?);
    notify::accounts(staff, &news).await?;
    notify::patient_side(&case.patient, CaregiverGroup::Roadmap, &news).await?;

    Ok(())
}
