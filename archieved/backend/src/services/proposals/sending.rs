use laravel::db::Json;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;

use crate::models::{
    Account, Assignment, ClinicalStage, Condition, Proposal, ProposalKind, ProposalStatus, RequestedChange,
    RoadmapChange, RoadmapItem, RoadmapVersion, Technique, TherapySession,
};
use crate::port::examinations::Examinations;
use crate::port::exercise_fit::{ExerciseFits, FitGroup};
use crate::port::settings::Settings;
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::refusal::Refusal;
use crate::services::{client_requests, clinic_time, examinations, roadmaps};

#[laravel::input]
#[validate(authenticated)]
pub struct NewProposal {
    pub client_key: Uuid,
    pub kind: ProposalKind,
    pub target_stage: Option<ClinicalStage>,
    pub changes: Option<Vec<ChangeInput>>,
    #[validate(required)]
    pub reason: String,
    pub evidence_session_id: Option<Uuid>,
    pub evidence_assessment_id: Option<Uuid>,
}

#[laravel::input]
pub struct ChangeInput {
    pub action: RequestedChange,
    pub technique_id: Uuid,
    pub note: Option<String>,
}

/// What the kind of proposal needs, checked.
#[derive(Default)]
struct Content {
    target_stage: Option<ClinicalStage>,
    condition_id: Option<Uuid>,
    roadmap_version_id: Option<Uuid>,
    changes: Option<Json<Vec<RoadmapChange>>>,
}

pub async fn send(account: &Account, actor: Actor, case: &mut Case, input: NewProposal) -> laravel::Result<Proposal> {
    let id = client_requests::once(account, input.client_key, "proposal.send", async || {
        case.lock().await?;
        case.require_active()?;
        require_treating(account, case).await?;
        let doctor = case
            .main_doctor_id()
            .await?
            .ok_or_else(|| Refusal::new("wrong_state", "This episode has no main doctor."))?;
        let is_pending = Proposal::query()
            .filter(Proposal::episode_id.eq(case.episode.id) & Proposal::kind.eq(input.kind))
            .filter(Proposal::status.eq(ProposalStatus::Pending))
            .exists()
            .await?;
        if is_pending {
            return Err(Refusal::new(
                "proposal_pending",
                "The main doctor still has a proposal of this kind to decide.",
            )
            .into());
        }
        if let Some(session_id) = input.evidence_session_id {
            require_session(case, session_id).await?;
        }

        let kind = input.kind;
        let (reason, session_id) = (input.reason.clone(), input.evidence_session_id);
        let content = match kind {
            ProposalKind::ClinicalStage => stage_change(case, &input).await?,
            ProposalKind::RoadmapChange => roadmap_change(case, input.changes.unwrap_or_default()).await?,
        };
        let proposal = create!(Proposal {
            episode_id: case.episode.id,
            therapist_id: account.id,
            doctor_id: doctor,
            kind: kind,
            target_stage: content.target_stage,
            changes: content.changes,
            roadmap_version_id: content.roadmap_version_id,
            condition_id: content.condition_id,
            therapy_session_id: session_id,
            reason: reason,
            status: ProposalStatus::Pending,
        })
        .await?;
        let action = match kind {
            ProposalKind::ClinicalStage => "STAGE_CHANGE_REQUESTED",
            ProposalKind::RoadmapChange => "ROADMAP_CHANGE_REQUESTED",
        };
        super::decisions::log(account, actor, case, action, &proposal).await?;
        let news = notice(
            "proposal.sent",
            "Đề nghị mới từ KTV",
            "KTV vừa gửi một đề nghị. Mở ứng dụng để xem.",
        );
        notify::account(doctor, &news).await?;

        Ok(proposal.id)
    })
    .await?;

    Proposal::find_or_fail(id).await
}

/// Whoever only scores the patient, or no longer treats them, proposes nothing.
async fn require_treating(account: &Account, case: &Case) -> laravel::Result<()> {
    let is_treating = Assignment::query()
        .filter(Assignment::episode_id.eq(case.episode.id) & Assignment::therapist_id.eq(account.id))
        .filter(Assignment::ended_at.is_null() & Assignment::is_assessment_only.eq(false))
        .exists()
        .await?;
    if is_treating {
        return Ok(());
    }

    Err(Refusal::new(
        "not_assigned",
        "Only the therapist treating this patient may propose changes.",
    )
    .into())
}

async fn require_session(case: &Case, session_id: Uuid) -> laravel::Result<()> {
    let is_theirs = TherapySession::find(session_id)
        .await?
        .is_some_and(|it| it.episode_id == case.episode.id);
    if !is_theirs {
        invalid!(evidence_session_id => "This session belongs to another episode.");
    }

    Ok(())
}

/// The evidence is the latest Barthel score from an assessment a doctor ordered.
async fn stage_change(case: &Case, input: &NewProposal) -> laravel::Result<Content> {
    let Some(target_stage) = input.target_stage else {
        invalid!(target_stage => "Choose the stage you propose.");
    };
    if examinations::confirmed_stage(case.episode.id).await? == Some(target_stage) {
        invalid!(target_stage => "The patient is already in this stage.");
    }

    let max_days = laravel::resolve::<dyn Settings>()
        .await?
        .number("evidence_max_days")
        .await?;
    let latest = Condition::query()
        .filter(Condition::episode_id.eq(case.episode.id))
        .filter(Condition::order_id.is_not_null() & Condition::barthel.is_not_null())
        .order_by(Condition::recorded_at.desc())
        .first()
        .await?;
    let first_day = clinic_time::today().minus(max_days.days());
    let Some(latest) = latest.filter(|it| clinic_time::date_of(it.recorded_at) >= first_day) else {
        return Err(Refusal::new(
            "evidence_too_old",
            "The latest ordered assessment is missing or too old. Score the patient again first.",
        )
        .into());
    };
    if input.evidence_assessment_id.is_some_and(|id| id != latest.id) {
        invalid!(evidence_assessment_id => "Use the latest assessment.");
    }

    Ok(Content {
        target_stage: Some(target_stage),
        condition_id: Some(latest.id),
        ..Content::default()
    })
}

async fn roadmap_change(case: &Case, changes: Vec<ChangeInput>) -> laravel::Result<Content> {
    if changes.is_empty() {
        invalid!(changes => "Name at least one exercise.");
    }
    let version = roadmaps::approved_version(case.episode.id)
        .await?
        .ok_or_else(|| Refusal::new("roadmap_not_approved", "The patient has no approved roadmap."))?;
    let changes: Vec<RoadmapChange> = changes
        .into_iter()
        .map(|it| RoadmapChange {
            action: it.action,
            technique_id: it.technique_id,
            note: it.note,
        })
        .collect();
    check_changes(case, &version, &changes).await?;

    Ok(Content {
        roadmap_version_id: Some(version.id),
        changes: Some(Json(changes)),
        ..Content::default()
    })
}

async fn check_changes(case: &Case, version: &RoadmapVersion, changes: &[RoadmapChange]) -> laravel::Result<()> {
    let current = RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(version.id))
        .pluck(RoadmapItem::technique_id)
        .await?;

    for (index, change) in changes.iter().enumerate() {
        let is_new = change.action == RequestedChange::Add;
        let is_known = Technique::find(change.technique_id)
            .await?
            .is_some_and(|it| it.is_active || !is_new);
        let is_repeated = changes[..index].iter().any(|it| it.technique_id == change.technique_id);
        if !is_known || is_repeated || current.contains(&Some(change.technique_id)) == is_new {
            invalid!(format!("changes.{index}.technique_id") => "This exercise can't be changed this way.");
        }
    }

    let examination = laravel::resolve::<dyn Examinations>()
        .await?
        .latest(case.episode.id)
        .await?
        .ok_or_else(|| Refusal::new("missing_data", "The patient hasn't been examined yet."))?;
    let fits = laravel::resolve::<dyn ExerciseFits>()
        .await?
        .for_examination(examination.id)
        .await?;
    // Taking an exercise away or making it lighter is always worth asking...
    let is_refused = changes
        .iter()
        .filter(|it| matches!(it.action, RequestedChange::Add | RequestedChange::Change))
        .any(|change| {
            fits.iter().any(|it| {
                it.technique_id == change.technique_id && matches!(it.group, FitGroup::Locked | FitGroup::NotYet)
            })
        });
    if is_refused {
        return Err(Refusal::new(
            "exercise_not_allowed",
            "The latest examination doesn't allow this exercise. Ask the doctor to examine the patient again.",
        )
        .into());
    }

    Ok(())
}
