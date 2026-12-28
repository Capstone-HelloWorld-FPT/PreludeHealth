use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Alert, ClinicalFinding, Doctor, DocumentSection, Patient, RoadmapItem};

/// Pauses one roadmap item, or all of a patient's exercises.
#[model]
pub struct ExerciseLock {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub roadmap_item_id: Option<Uuid>,
    pub reason: String,
    pub alert_id: Option<Uuid>,
    pub finding_id: Option<Uuid>,
    pub section_id: Option<Uuid>,
    pub locked_at: Timestamp,
    pub unlocked_by: Option<i64>,
    pub unlocked_at: Option<Timestamp>,
    pub unlock_reason: Option<String>,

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
}
