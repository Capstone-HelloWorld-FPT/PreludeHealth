use laravel::crypt::Encrypted;
use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde_json::Value;

use crate::models::{Account, Patient};

/// A patient's profile as it was before a change.
#[model]
pub struct PatientProfileVersion {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub version_no: i32,
    #[serde(skip)]
    pub snapshot_enc: Encrypted<String>,
    pub changed_fields: Value,
    pub changed_by: i64,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(foreign_key = "changed_by")]
    pub changer: BelongsTo<Account>,
}
