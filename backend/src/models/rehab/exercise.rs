use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Patient, RoadmapItem};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SessionResult {
    Done,
    Partial,
    Skipped,
}

/// One time a roadmap item was done, and the account that marked it.
#[model]
pub struct ExerciseSession {
    pub id: Uuid,
    pub roadmap_item_id: Uuid,
    pub marked_by: i64,
    pub result: SessionResult,
    pub note: Option<String>,
    #[default]
    pub done_at: Timestamp,

    #[belongs_to]
    pub roadmap_item: BelongsTo<RoadmapItem>,
    #[belongs_to(foreign_key = "marked_by")]
    pub marker: BelongsTo<Account>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Severity {
    Mild,
    Moderate,
    Severe,
}

#[model]
pub struct SymptomReport {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub session_id: Option<Uuid>,
    pub symptoms: String,
    pub severity: Severity,
    #[default]
    pub reported_at: Timestamp,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(foreign_key = "session_id")]
    pub session: BelongsTo<Option<ExerciseSession>>,
}
