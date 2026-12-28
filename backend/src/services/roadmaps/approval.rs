//! Approving or rejecting a draft. Everything is checked again at that moment, against the latest examination.

use std::collections::{HashMap, HashSet};

use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;

use super::view::home_days;
use crate::models::{
    Account, Citation, DocumentSection, DocumentStatus, ExerciseLock, ItemGroup, LockReason, RoadmapItem,
    RoadmapVersion, RoadmapVersionStatus, Technique,
};
use crate::port::caregivers::CaregiverGroup;
use crate::port::examinations::{Examinations, LatestExamination};
use crate::port::exercise_fit::{ExerciseFit, ExerciseFits, FitGroup};
use crate::port::settings::Settings;
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::refusal::Refusal;

/// Sections in use have this status; a draft may cite no other.
const ACTIVE_SECTION: &str = "active";

pub async fn reject(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    version_id: Uuid,
    reason: String,
) -> laravel::Result<RoadmapVersion> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut version = RoadmapVersion::find_or_fail(version_id).await?;
        if version.status == RoadmapVersionStatus::Rejected {
            return Ok(version);
        }
        require_draft(&version)?;

        update!(version {
            status: RoadmapVersionStatus::Rejected,
            reason: reason,
        })
        .await?;
        actor
            .entry(account, "ROADMAP_REJECTED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("roadmap_version", version.id)
            .record()
            .await?;

        Ok(version)
    })
    .await
}

pub async fn approve(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    version_id: Uuid,
) -> laravel::Result<RoadmapVersion> {
    let outcome = db::transaction(async |_| {
        case.lock().await?;
        let mut version = RoadmapVersion::find_or_fail(version_id).await?;
        if version.status == RoadmapVersionStatus::Approved {
            return Ok(Ok(version));
        }
        require_draft(&version)?;
        case.require_active()?;

        let mut items = RoadmapItem::query()
            .filter(RoadmapItem::roadmap_version_id.eq(version.id))
            .order_by(RoadmapItem::sort_order.asc())
            .get()
            .await?;
        // The draft stays outdated even though the approval fails, so commit before refusing...
        if !are_sources_active(&items).await? {
            update!(version {
                status: RoadmapVersionStatus::Outdated,
            })
            .await?;
            return Ok(Err(Refusal::new(
                "source_inactive",
                "An exercise cites a document that is no longer in use. Make a new draft.",
            )));
        }

        let examination = require_examination(case.episode.id).await?;
        check_items(&examination, &mut items).await?;
        replace_running_version(account, actor, case, &mut version, &items).await?;
        update!(version {
            status: RoadmapVersionStatus::Approved,
            approved_by: account.id,
            approved_at: laravel::now(),
            clinical_record_id: examination.id,
        })
        .await?;
        actor
            .entry(account, "ROADMAP_APPROVED")
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("roadmap_version", version.id)
            .record()
            .await?;
        tell_about_approval(case).await?;

        Ok(Ok(version))
    })
    .await?;

    Ok(outcome?)
}

fn require_draft(version: &RoadmapVersion) -> Result<(), Refusal> {
    match version.status {
        RoadmapVersionStatus::Draft => Ok(()),
        RoadmapVersionStatus::Outdated => Err(Refusal::new(
            "draft_outdated",
            "The examination or a source changed after this draft. Make a new one.",
        )),
        _ => Err(Refusal::new("wrong_state", "Only a draft can be decided.")),
    }
}

async fn are_sources_active(items: &[RoadmapItem]) -> laravel::Result<bool> {
    let technique_ids: HashSet<Uuid> = items.iter().filter_map(|it| it.technique_id).collect();
    let techniques = Technique::find_many(technique_ids.into_iter().collect::<Vec<_>>()).await?;
    let mut section_ids: HashSet<Uuid> = techniques.iter().filter_map(|it| it.section_id).collect();
    section_ids.extend(
        Citation::query()
            .filter(Citation::roadmap_item_id.is_in(items.iter().map(|it| it.id).collect::<Vec<_>>()))
            .pluck(Citation::section_id)
            .await?,
    );
    let sections = DocumentSection::query()
        .filter(DocumentSection::id.is_in(section_ids.into_iter().collect::<Vec<_>>()))
        .with(DocumentSection::document)
        .get()
        .await?;

    Ok(techniques.iter().all(|it| it.is_active)
        && sections.iter().all(|section| {
            section.status == ACTIVE_SECTION
                && section.document.status == DocumentStatus::Published
                && section.document.suspend_reason.is_none()
        }))
}

/// The latest examination, if it allows outpatient treatment at all.
pub async fn require_examination(episode_id: Uuid) -> laravel::Result<LatestExamination> {
    let examination = laravel::resolve::<dyn Examinations>()
        .await?
        .latest(episode_id)
        .await?
        .ok_or_else(|| Refusal::new("missing_data", "The patient hasn't been examined yet."))?;

    if !examination.is_stroke {
        return Err(Refusal::new("not_stroke", "The diagnosis isn't a stroke.").into());
    }
    if examination.is_new_stroke_suspected {
        return Err(Refusal::new("new_stroke_suspected", "A new stroke is suspected.").into());
    }
    if !examination.is_outpatient_fit {
        return Err(Refusal::new(
            "not_outpatient_fit",
            "No doctor recorded that the patient is fit for outpatient treatment.",
        )
        .into());
    }

    Ok(examination)
}

/// Groups every exercise again and refuses the first one that may not be approved.
async fn check_items(examination: &LatestExamination, items: &mut [RoadmapItem]) -> laravel::Result<()> {
    if !examination.is_stage_confirmed || items.is_empty() {
        return Err(Refusal::new(
            "missing_data",
            "The roadmap needs a confirmed stage and at least one exercise.",
        )
        .into());
    }
    let is_caution_allowed_at_home = laravel::resolve::<dyn Settings>()
        .await?
        .choices()
        .await?
        .caution_exercises_at_home;
    let fits: HashMap<Uuid, ExerciseFit> = laravel::resolve::<dyn ExerciseFits>()
        .await?
        .for_examination(examination.id)
        .await?
        .into_iter()
        .map(|fit| (fit.technique_id, fit))
        .collect();

    for item in items {
        let fit = item.technique_id.and_then(|id| fits.get(&id));
        let group = group_of(item, fit)?;
        check_written_parts(item, group, is_caution_allowed_at_home)?;

        let reasons = fit.map(|it| it.reasons.join("\n")).filter(|it| !it.is_empty());
        update!(item {
            fit_group: group,
            group_reason: reasons,
        })
        .await?;
    }

    Ok(())
}

fn group_of(item: &RoadmapItem, fit: Option<&ExerciseFit>) -> Result<ItemGroup, Refusal> {
    match fit.map(|it| it.group) {
        Some(FitGroup::Suitable) => Ok(ItemGroup::Suitable),
        Some(FitGroup::Caution) => Ok(ItemGroup::Caution),
        Some(FitGroup::NotYet | FitGroup::Locked) => Err(Refusal::new(
            "exercise_not_allowed",
            format!(
                "This exercise isn't allowed after the latest examination: {}.",
                item.title
            ),
        )),
        Some(FitGroup::MissingData) | None => Err(Refusal::new(
            "missing_data",
            format!(
                "The examination doesn't say enough about this exercise: {}.",
                item.title
            ),
        )),
    }
}

/// The parts only the doctor can write; the system never fills them in.
fn check_written_parts(item: &RoadmapItem, group: ItemGroup, is_caution_allowed_at_home: bool) -> Result<(), Refusal> {
    let is_blank = |text: &Option<String>| text.as_deref().is_none_or(|it| it.trim().is_empty());

    if is_blank(&item.dose) {
        return Err(Refusal::new(
            "dose_missing",
            format!("Write the dose of: {}.", item.title),
        ));
    }
    if item.is_home && (home_days(item).is_empty() || item.home_times_per_day.is_none_or(|times| times < 1)) {
        return Err(Refusal::new(
            "home_plan_missing",
            format!("Choose the days and times a day at home for: {}.", item.title),
        ));
    }
    if group == ItemGroup::Suitable {
        return Ok(());
    }

    if item.is_home && !is_caution_allowed_at_home {
        return Err(Refusal::new(
            "caution_not_allowed_at_home",
            format!("The head doesn't allow this exercise at home: {}.", item.title),
        ));
    }
    let lacks_home_note = item.is_home && (is_blank(&item.home_support) || is_blank(&item.home_stop_when));
    if is_blank(&item.safety_note) || lacks_home_note {
        return Err(Refusal::new(
            "safety_note_missing",
            format!("Write why and how this exercise stays safe: {}.", item.title),
        ));
    }

    Ok(())
}

/// Archives the version in use, and keeps what must survive it: treatment consents and locks set by alerts.
async fn replace_running_version(
    account: &Account,
    actor: Actor,
    case: &Case,
    version: &mut RoadmapVersion,
    items: &[RoadmapItem],
) -> laravel::Result<()> {
    let Some(mut running) = super::approved_version(case.episode.id).await? else {
        let root = version.id;
        update!(version { consent_root_id: root }).await?;
        return Ok(());
    };
    let old_items = RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(running.id))
        .get()
        .await?;

    let root = if adds_technique_or_risk(&old_items, items) {
        version.id
    } else {
        running.consent_root_id.unwrap_or(running.id)
    };
    update!(running {
        status: RoadmapVersionStatus::Archived,
    })
    .await?;
    update!(version { consent_root_id: root }).await?;
    carry_alert_locks(&old_items, items).await?;

    actor
        .entry(account, "ROADMAP_REPLACED")
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("roadmap_version", running.id)
        .record()
        .await
}

/// Whether the patient must be asked again (ADR-16). The dose is free text, so a higher dose in it can't be noticed.
fn adds_technique_or_risk(old: &[RoadmapItem], new: &[RoadmapItem]) -> bool {
    new.iter().any(|item| {
        let Some(before) = old.iter().find(|it| it.technique_id == item.technique_id) else {
            return true;
        };
        let needs_caution = item.fit_group == Some(ItemGroup::Caution) && before.fit_group != Some(ItemGroup::Caution);
        let more_at_home = item.is_home
            && (!before.is_home
                || home_days(item).len() > home_days(before).len()
                || item.home_times_per_day > before.home_times_per_day);

        needs_caution || more_at_home
    })
}

/// A new version must not quietly reopen an exercise that an alert locked.
async fn carry_alert_locks(old: &[RoadmapItem], new: &[RoadmapItem]) -> laravel::Result<()> {
    let locks = ExerciseLock::query()
        .filter(ExerciseLock::roadmap_item_id.is_in(old.iter().map(|it| it.id).collect::<Vec<_>>()))
        .filter(ExerciseLock::reason.eq(LockReason::Alert) & ExerciseLock::unlocked_at.is_null())
        .get()
        .await?;

    for lock in locks {
        let technique = old
            .iter()
            .find(|it| Some(it.id) == lock.roadmap_item_id)
            .and_then(|it| it.technique_id);
        let Some(item) = new.iter().find(|it| it.technique_id == technique) else {
            continue;
        };
        create!(ExerciseLock {
            patient_id: lock.patient_id,
            roadmap_item_id: item.id,
            reason: lock.reason,
            alert_id: lock.alert_id,
            locked_at: lock.locked_at,
        })
        .await?;
    }

    Ok(())
}

async fn tell_about_approval(case: &Case) -> laravel::Result<()> {
    let news = notice(
        "roadmap.approved",
        "Lộ trình mới",
        "Có lộ trình mới được duyệt. Mở ứng dụng để xem.",
    );
    notify::accounts(case.therapist_ids().await?, &news).await?;
    notify::patient_side(&case.patient, CaregiverGroup::Roadmap, &news).await?;

    Ok(())
}
