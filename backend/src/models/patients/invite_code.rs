use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::Patient;

/// A one-time code the patient hands a caregiver to link their accounts.
#[model]
pub struct InviteCode {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub code: String,
    pub expires_at: Timestamp,
    pub used_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
}
