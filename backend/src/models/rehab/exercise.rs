use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Alert, Patient, RoadmapItem, StoredFile, SymptomRule, TherapySession};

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
    pub therapy_session_id: Option<Uuid>,
    #[default]
    pub version_no: i32,
    pub replaces_id: Option<Uuid>,
    pub skip_reason: Option<String>,
    pub sets: Option<i16>,
    pub reps: Option<i16>,
    pub reaction: Option<String>,
    #[default]
    pub is_self_confirmed: bool,
    pub video_file_id: Option<Uuid>,
    pub video_verdict: Option<String>,
    pub video_comment: Option<String>,
    pub video_reviewed_by: Option<i64>,
    pub client_key: Option<Uuid>,
    pub received_at: Option<Timestamp>,

    #[belongs_to]
    pub roadmap_item: BelongsTo<RoadmapItem>,
    #[belongs_to(foreign_key = "marked_by")]
    pub marker: BelongsTo<Account>,
    #[belongs_to]
    pub therapy_session: BelongsTo<Option<TherapySession>>,
    #[belongs_to]
    pub replaces: BelongsTo<Option<ExerciseSession>>,
    #[belongs_to]
    pub video_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to(foreign_key = "video_reviewed_by")]
    pub video_reviewer: BelongsTo<Option<Account>>,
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
    pub rule_id: Option<Uuid>,
    pub alert_id: Option<Uuid>,
    #[default]
    pub source: String,
    pub reported_by: Option<i64>,
    pub client_key: Option<Uuid>,
    pub received_at: Option<Timestamp>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(foreign_key = "session_id")]
    pub session: BelongsTo<Option<ExerciseSession>>,
    #[belongs_to]
    pub rule: BelongsTo<Option<SymptomRule>>,
    #[belongs_to]
    pub alert: BelongsTo<Option<Alert>>,
    #[belongs_to(foreign_key = "reported_by")]
    pub reporter: BelongsTo<Option<Account>>,
}
