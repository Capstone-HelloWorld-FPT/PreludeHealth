use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Caregiver, Patient, RoadmapVersion, Therapist};

#[model]
pub struct RehabExercise {
    pub id: Uuid,
    pub roadmap_version_id: Uuid,
    pub name: String,
    pub instructions: String,
    pub frequency: String,
    pub stop_signs: Option<String>,
    #[default]
    pub is_home: bool,

    #[belongs_to]
    pub roadmap_version: BelongsTo<RoadmapVersion>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SessionResult {
    Done,
    Partial,
    Skipped,
}

/// One time an exercise was done, marked by exactly one of the patient, a caregiver or a therapist.
#[model]
pub struct ExerciseSession {
    pub id: Uuid,
    pub rehab_exercise_id: Uuid,
    pub patient_id: Option<Uuid>,
    pub caregiver_id: Option<i64>,
    pub therapist_id: Option<i64>,
    pub result: SessionResult,
    pub note: Option<String>,
    #[default]
    pub done_at: Timestamp,

    #[belongs_to]
    pub rehab_exercise: BelongsTo<RehabExercise>,
    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to(owner_key = "account_id")]
    pub caregiver: BelongsTo<Option<Caregiver>>,
    #[belongs_to(owner_key = "account_id")]
    pub therapist: BelongsTo<Option<Therapist>>,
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
    pub session_id: Uuid,
    pub symptoms: String,
    pub severity: Severity,
    #[default]
    pub reported_at: Timestamp,

    #[belongs_to(foreign_key = "session_id")]
    pub session: BelongsTo<ExerciseSession>,
}
