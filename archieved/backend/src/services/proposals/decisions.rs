use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;

use crate::models::{
    Account, Citation, ClinicalStage, ItemOrigin, Proposal, ProposalKind, ProposalStatus, RequestedChange,
    RoadmapChange, RoadmapItem, RoadmapItemLabel, RoadmapVersion, RoadmapVersionStatus, Technique,
};
use crate::port::examinations::Examinations;
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::refusal::Refusal;
use crate::services::{examinations, roadmaps};

#[laravel::input]
#[validate(authenticated)]
pub struct Decision {
    pub accepted: bool,
    pub reason: Option<String>,
    /// Another stage than the therapist proposed. Needs a reason.
    pub target_stage: Option<ClinicalStage>,
    /// Only these exercises of the proposal; all of them when left out.
    pub accepted_technique_ids: Option<Vec<Uuid>>,
}

pub async fn decide(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    proposal_id: Uuid,
    decision: Decision,
) -> laravel::Result<Proposal> {
    let has_reason = decision.reason.as_deref().is_some_and(|it| !it.trim().is_empty());
    if !decision.accepted && !has_reason {
        invalid!(reason => "Say why you reject it.");
    }
    let wanted = if decision.accepted {
        ProposalStatus::Accepted
    } else {
        ProposalStatus::Rejected
    };

    Box::pin(db::transaction(async |_| {
        case.lock().await?;
        let mut proposal = Proposal::find_or_fail(proposal_id).await?;
        if proposal.status == wanted {
            return Ok(proposal);
        }
        if proposal.status != ProposalStatus::Pending {
            return Err(Refusal::new("wrong_state", "This proposal is already decided.").into());
        }

        let mut examination_id = None;
        let mut draft_id = None;
        if decision.accepted {
            case.require_active()?;
            match proposal.kind {
                ProposalKind::ClinicalStage => {
                    let proposed = proposal.target_stage.or_abort(404)?;
                    let stage = decision.target_stage.unwrap_or(proposed);
                    if stage != proposed && !has_reason {
                        invalid!(reason => "Say why you choose another stage.");
                    }
                    let note = decision.reason.clone();
                    let id = Box::pin(examinations::store_stage(account, actor, case, stage, note)).await?;
                    examination_id = Some(id);
                }
                ProposalKind::RoadmapChange => {
                    draft_id = Some(draft(account, case, &proposal, decision.accepted_technique_ids.as_deref()).await?);
                }
            }
        }
        update!(proposal {
            status: wanted,
            decision_reason: decision.reason.clone(),
            decided_at: laravel::now(),
            doctor_id: account.id,
            clinical_record_id: examination_id,
            draft_id: draft_id,
        })
        .await?;
        log(account, actor, case, action_for(&proposal), &proposal).await?;
        let news = notice(
            "proposal.decided",
            "Đề nghị đã có quyết định",
            "Bác sĩ đã trả lời đề nghị của bạn. Mở ứng dụng để xem.",
        );
        notify::account(proposal.therapist_id, &news).await?;

        Ok(proposal)
    }))
    .await
}

fn action_for(proposal: &Proposal) -> &'static str {
    match (proposal.kind, proposal.status) {
        (ProposalKind::ClinicalStage, ProposalStatus::Accepted) => "STAGE_CHANGE_ACCEPTED",
        (ProposalKind::ClinicalStage, _) => "STAGE_CHANGE_REJECTED",
        (ProposalKind::RoadmapChange, ProposalStatus::Accepted) => "ROADMAP_CHANGE_ACCEPTED",
        (ProposalKind::RoadmapChange, _) => "ROADMAP_CHANGE_REJECTED",
    }
}

/// Copies the running version with the accepted changes. The doctor completes and approves it like any other draft, so
/// a new exercise has no dose yet and a changed one keeps the old dose until the doctor writes another.
async fn draft(account: &Account, case: &Case, proposal: &Proposal, only: Option<&[Uuid]>) -> laravel::Result<Uuid> {
    let changes: Vec<&RoadmapChange> = proposal
        .changes
        .iter()
        .flat_map(|it| &it.0)
        .filter(|it| only.is_none_or(|ids| ids.contains(&it.technique_id)))
        .collect();
    if changes.is_empty() {
        invalid!(accepted_technique_ids => "Choose at least one exercise of the proposal.");
    }
    let running = roadmaps::approved_version(case.episode.id)
        .await?
        .ok_or_else(|| Refusal::new("roadmap_not_approved", "The patient has no approved roadmap."))?;
    let latest_no = RoadmapVersion::query()
        .filter(RoadmapVersion::episode_id.eq(case.episode.id))
        .order_by(RoadmapVersion::version_no.desc())
        .first_or_fail()
        .await?
        .version_no;
    let examination = laravel::resolve::<dyn Examinations>()
        .await?
        .latest(case.episode.id)
        .await?;
    let version = create!(RoadmapVersion {
        episode_id: case.episode.id,
        version_no: latest_no + 1,
        status: RoadmapVersionStatus::Draft,
        clinical_record_id: examination.map_or(running.clinical_record_id, |it| it.id),
        condition_id: running.condition_id,
        based_on_version_id: running.id,
        created_by: account.id,
    })
    .await?;

    let items = RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(running.id))
        .order_by(RoadmapItem::sort_order.asc())
        .get()
        .await?;
    let last = items.last().map_or(0, |it| it.sort_order);
    let present: Vec<Option<Uuid>> = items.iter().map(|it| it.technique_id).collect();
    for item in items {
        let change = changes.iter().find(|it| Some(it.technique_id) == item.technique_id);
        let label = match change.map(|it| it.action) {
            Some(RequestedChange::Remove) => continue,
            Some(RequestedChange::ReduceDose | RequestedChange::Change) => RoadmapItemLabel::Changed,
            Some(RequestedChange::Add) | None => RoadmapItemLabel::Kept,
        };
        copy_item(version.id, item, label).await?;
    }

    let added: Vec<Uuid> = changes
        .iter()
        .filter(|it| it.action == RequestedChange::Add && !present.contains(&Some(it.technique_id)))
        .map(|it| it.technique_id)
        .collect();
    for (position, technique) in (last + 1..).zip(Technique::find_many(added).await?) {
        create!(RoadmapItem {
            roadmap_version_id: version.id,
            technique_id: technique.id,
            title: technique.name,
            label: RoadmapItemLabel::New,
            sort_order: position,
            origin: ItemOrigin::Doctor,
        })
        .await?;
    }

    Ok(version.id)
}

async fn copy_item(version_id: Uuid, item: RoadmapItem, label: RoadmapItemLabel) -> laravel::Result<()> {
    let citations = Citation::query()
        .filter(Citation::roadmap_item_id.eq(item.id))
        .get()
        .await?;
    let copy = create!(RoadmapItem {
        roadmap_version_id: version_id,
        technique_id: item.technique_id,
        title: item.title,
        dose: item.dose,
        label: label,
        sort_order: item.sort_order,
        frequency: item.frequency,
        stop_signs: item.stop_signs,
        is_home: item.is_home,
        home_days: item.home_days,
        home_times_per_day: item.home_times_per_day,
        fit_group: item.fit_group,
        group_reason: item.group_reason,
        origin: item.origin,
        safety_note: item.safety_note,
        home_support: item.home_support,
        home_stop_when: item.home_stop_when,
    })
    .await?;
    for citation in citations {
        create!(Citation {
            section_id: citation.section_id,
            roadmap_item_id: copy.id,
            quote: citation.quote,
            page: citation.page,
        })
        .await?;
    }

    Ok(())
}

pub(super) async fn log(
    account: &Account,
    actor: Actor,
    case: &Case,
    action: &str,
    proposal: &Proposal,
) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("proposal", proposal.id)
        .record()
        .await
}
