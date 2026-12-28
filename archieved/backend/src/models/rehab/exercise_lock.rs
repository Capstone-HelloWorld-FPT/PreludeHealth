use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Alert, ClinicalFinding, ClinicalRecord, Doctor, DocumentSection, Patient, RoadmapItem};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum LockReason {
    Alert,
    /// The latest examination found something that rules the exercise out.
    Contraindicated,
    /// The latest examination says it's too early for the exercise.
    NotYet,
    /// The exercise now needs caution; until the doctor decides in a new draft, it isn't done at home.
    Caution,
    Hospitalized,
}

/// Pauses one roadmap item, or all of a patient's exercises.
#[model]
pub struct ExerciseLock {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub roadmap_item_id: Option<Uuid>,
    pub reason: LockReason,
    pub alert_id: Option<Uuid>,
    pub finding_id: Option<Uuid>,
    pub section_id: Option<Uuid>,
    pub locked_at: Timestamp,
    pub unlocked_by: Option<i64>,
    pub unlocked_at: Option<Timestamp>,
    pub unlock_reason: Option<String>,
    pub clinical_record_id: Option<Uuid>,
    #[default]
    pub is_home_only: bool,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub roadmap_item: BelongsTo<Option<RoadmapItem>>,
    #[belongs_to]
    pub alert: BelongsTo<Option<Alert>>,
    #[belongs_to]
    pub finding: BelongsTo<Option<ClinicalFinding>>,
    #[belongs_to]
    pub section: BelongsTo<Option<DocumentSection>>,
    #[belongs_to(foreign_key = "unlocked_by", owner_key = "account_id")]
    pub unlocker: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub clinical_record: BelongsTo<Option<ClinicalRecord>>,
}
