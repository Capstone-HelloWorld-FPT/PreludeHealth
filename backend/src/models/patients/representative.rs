use laravel::crypt::Encrypted;
use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Patient, StoredFile};

/// Who decides for a patient who can't.
#[model]
pub struct Representative {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub account_id: Option<i64>,
    pub rep_type: String,
    pub full_name: String,
    pub phone: Option<String>,
    #[serde(skip)]
    pub national_id_enc: Option<Encrypted<String>>,
    pub relationship: Option<String>,
    pub document_type: Option<String>,
    pub document_file_id: Option<Uuid>,
    pub created_by: i64,
    pub started_at: Timestamp,
    pub ended_at: Option<Timestamp>,
    pub end_reason: Option<String>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub document_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
