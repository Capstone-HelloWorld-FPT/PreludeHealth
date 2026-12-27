use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use crate::models::{Account, Patient, Representative};

/// A request about personal data, such as a copy or its deletion.
#[model]
pub struct DataRequest {
    pub id: Uuid,
    pub patient_id: Option<Uuid>,
    pub account_id: Option<i64>,
    pub representative_id: Option<Uuid>,
    pub kind: String,
    pub channel: String,
    pub content: String,
    pub received_by: Option<i64>,
    pub received_at: Timestamp,
    pub acknowledged_at: Option<Timestamp>,
    #[default]
    pub is_third_party_needed: bool,
    pub due_on: Date,
    pub extended_to: Option<Date>,
    pub extension_reason: Option<String>,
    pub handled_by: Option<i64>,
    pub status: String,
    pub result_note: Option<String>,
    pub kept_data_reason: Option<String>,
    pub completed_at: Option<Timestamp>,

    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub representative: BelongsTo<Option<Representative>>,
    #[belongs_to(foreign_key = "received_by")]
    pub receiver: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "handled_by")]
    pub handler: BelongsTo<Option<Account>>,
}
