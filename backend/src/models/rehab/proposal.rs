use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::models::{Condition, Doctor, RehabStage, RoadmapVersion, Therapist, TherapySession, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ProposalStatus {
    Pending,
    Approved,
    Rejected,
}

/// A therapist asks the doctor to move the patient to another stage.
#[model]
pub struct Proposal {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub therapist_id: i64,
    pub doctor_id: i64,
    pub target_stage: Option<RehabStage>,
    pub reason: String,
    pub evidence: Option<String>,
    pub status: ProposalStatus,
    pub decision_reason: Option<String>,
    #[default]
    pub created_at: Timestamp,
    pub decided_at: Option<Timestamp>,
    #[default]
    pub kind: String,
    pub roadmap_version_id: Option<Uuid>,
    pub condition_id: Option<Uuid>,
    pub therapy_session_id: Option<Uuid>,
    pub changes: Option<Value>,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(owner_key = "account_id")]
    pub therapist: BelongsTo<Therapist>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Doctor>,
    #[belongs_to]
    pub roadmap_version: BelongsTo<Option<RoadmapVersion>>,
    #[belongs_to]
    pub condition: BelongsTo<Option<Condition>>,
    #[belongs_to]
    pub therapy_session: BelongsTo<Option<TherapySession>>,
}
