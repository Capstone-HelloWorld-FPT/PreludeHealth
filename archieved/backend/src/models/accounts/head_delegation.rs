use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use crate::models::{Account, Doctor, StoredFile};

/// Lets another doctor act for the department head for a while.
#[model]
pub struct HeadDelegation {
    pub id: Uuid,
    pub head_doctor_id: i64,
    pub delegate_doctor_id: i64,
    pub kind: String,
    pub starts_on: Date,
    pub ends_on: Option<Date>,
    pub document_file_id: Option<Uuid>,
    pub approval_file_id: Option<Uuid>,
    pub created_by: i64,
    #[default]
    pub created_at: Timestamp,
    pub revoked_at: Option<Timestamp>,

    #[belongs_to(owner_key = "account_id")]
    pub head_doctor: BelongsTo<Doctor>,
    #[belongs_to(owner_key = "account_id")]
    pub delegate_doctor: BelongsTo<Doctor>,
    #[belongs_to]
    pub document_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to]
    pub approval_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
