//! What therapists ask the main doctor to change: the clinical stage or the approved roadmap.

use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;

use crate::models::{
    ClinicalStage, Proposal, ProposalKind, ProposalStatus, RoadmapChange, RoadmapVersion, RoadmapVersionStatus,
    TreatmentEpisode,
};
use crate::services::people::{AccountRef, PatientRef, People};

pub mod decisions;
pub mod reminders;
pub mod sending;

#[derive(Serialize)]
pub struct ProposalView {
    id: Uuid,
    episode_id: Uuid,
    patient: PatientRef,
    kind: ProposalKind,
    target_stage: Option<ClinicalStage>,
    changes: Option<Vec<RoadmapChange>>,
    /// The roadmap changed after the therapist wrote this.
    is_for_earlier_version: bool,
    reason: String,
    evidence_session_id: Option<Uuid>,
    evidence_assessment_id: Option<Uuid>,
    status: ProposalStatus,
    sent_by: AccountRef,
    created_at: Timestamp,
    decision_reason: Option<String>,
    decided_at: Option<Timestamp>,
}

pub async fn view(proposal: Proposal) -> laravel::Result<ProposalView> {
    views(vec![proposal]).await?.pop().or_abort(404)
}

pub async fn views(proposals: Vec<Proposal>) -> laravel::Result<Vec<ProposalView>> {
    let episodes = TreatmentEpisode::find_many(proposals.iter().map(|it| it.episode_id).collect::<Vec<_>>()).await?;
    let versions = RoadmapVersion::find_many(
        proposals
            .iter()
            .filter_map(|it| it.roadmap_version_id)
            .collect::<Vec<_>>(),
    )
    .await?;
    let people = People::load(
        proposals.iter().map(|it| it.therapist_id),
        episodes.iter().map(|it| it.patient_id),
    )
    .await?;

    proposals
        .into_iter()
        .map(|proposal| {
            let episode = episodes.iter().find(|it| it.id == proposal.episode_id).or_abort(404)?;
            let is_for_earlier_version = versions
                .iter()
                .any(|it| Some(it.id) == proposal.roadmap_version_id && it.status != RoadmapVersionStatus::Approved);

            Ok(ProposalView {
                patient: people.patient(episode.patient_id)?,
                sent_by: people.account(proposal.therapist_id)?,
                id: proposal.id,
                episode_id: proposal.episode_id,
                kind: proposal.kind,
                target_stage: proposal.target_stage,
                changes: proposal.changes.map(|it| it.0),
                is_for_earlier_version,
                reason: proposal.reason,
                evidence_session_id: proposal.therapy_session_id,
                evidence_assessment_id: proposal.condition_id,
                status: proposal.status,
                created_at: proposal.created_at,
                decision_reason: proposal.decision_reason,
                decided_at: proposal.decided_at,
            })
        })
        .collect()
}
