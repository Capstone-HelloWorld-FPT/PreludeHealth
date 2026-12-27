use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::{Date, Time};

use crate::models::{Account, StoredFile};

/// One version of a staff member's licence to practise.
#[model]
pub struct PracticeRegistration {
    pub id: Uuid,
    pub account_id: i64,
    pub version_no: i32,
    pub license_no: String,
    pub practice_scope: String,
    pub license_expires_on: Option<Date>,
    pub practising_since: Option<Date>,
    pub other_workplace: Option<String>,
    pub status: String,
    pub submitted_on: Option<Date>,
    pub completed_on: Option<Date>,
    pub evidence_file_id: Option<Uuid>,
    #[default]
    pub created_at: Timestamp,
    pub ended_at: Option<Timestamp>,

    #[belongs_to]
    pub account: BelongsTo<Account>,
    #[belongs_to]
    pub evidence_file: BelongsTo<Option<StoredFile>>,
}

/// When and where a registration allows them to practise each week.
#[model]
pub struct PracticeHour {
    pub id: Uuid,
    pub registration_id: Uuid,
    pub place: String,
    pub weekday: i16,
    pub starts_at: Time,
    pub ends_at: Time,

    #[belongs_to]
    pub registration: BelongsTo<PracticeRegistration>,
}
