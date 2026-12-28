use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Patient, StoredFile};

/// What is known of a patient who arrived in an emergency, before a full record exists.
#[model]
pub struct EmergencyRecord {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub estimated_age: Option<i16>,
    pub arrived_at: Timestamp,
    pub medicines_used: Option<String>,
    pub injury_site: Option<String>,
    pub called_113_at: Option<Timestamp>,
    pub transferred_to: Option<String>,
    pub treatment_note: Option<String>,
    pub refusal_file_id: Option<Uuid>,
    pub recorded_by: i64,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub refusal_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to(foreign_key = "recorded_by")]
    pub recorder: BelongsTo<Account>,
}
