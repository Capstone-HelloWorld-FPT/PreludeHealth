use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Doctor, Patient, Visit};

/// A doctor's view on whether the patient can consent for themselves.
#[model]
pub struct CapacityAssessment {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub doctor_id: Option<i64>,
    pub visit_id: Option<Uuid>,
    pub can_consent: bool,
    pub reason: String,
    pub assessed_at: Timestamp,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub visit: BelongsTo<Option<Visit>>,
}
