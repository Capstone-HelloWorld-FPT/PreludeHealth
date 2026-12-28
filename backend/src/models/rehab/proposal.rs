use laravel::db::Json;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{
    ClinicalRecord, ClinicalStage, Condition, Doctor, RoadmapVersion, Therapist, TherapySession, TreatmentEpisode,
};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ProposalStatus {
    Pending,
    Accepted,
    Rejected,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ProposalKind {
    ClinicalStage,
    RoadmapChange,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RequestedChange {
    Add,
    Remove,
    ReduceDose,
    Change,
}

/// One exercise the therapist wants changed. The note is free text; the doctor writes the dose.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct RoadmapChange {
    pub action: RequestedChange,
    pub technique_id: Uuid,
    pub note: Option<String>,
}

/// A therapist asks the main doctor to change the clinical stage or the approved roadmap.
#[model]
pub struct Proposal {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub therapist_id: i64,
    pub doctor_id: i64,
    pub target_stage: Option<ClinicalStage>,
    pub reason: String,
    pub evidence: Option<String>,
    pub status: ProposalStatus,
    pub decision_reason: Option<String>,
    #[default]
    pub created_at: Timestamp,
    pub decided_at: Option<Timestamp>,
    pub kind: ProposalKind,
    pub roadmap_version_id: Option<Uuid>,
    pub condition_id: Option<Uuid>,
    pub therapy_session_id: Option<Uuid>,
    pub changes: Option<Json<Vec<RoadmapChange>>>,
    /// The examination version that accepting it created.
    pub clinical_record_id: Option<Uuid>,
    /// The draft that accepting it created.
    pub draft_id: Option<Uuid>,
    #[default]
    pub reminders_sent: i16,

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
    #[belongs_to]
    pub clinical_record: BelongsTo<Option<ClinicalRecord>>,
    #[belongs_to]
    pub draft: BelongsTo<Option<RoadmapVersion>>,
}
