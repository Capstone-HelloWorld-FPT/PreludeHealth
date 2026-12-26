use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Doctor, RehabStage, Therapist, TreatmentEpisode};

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

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(owner_key = "account_id")]
    pub therapist: BelongsTo<Therapist>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Doctor>,
}
