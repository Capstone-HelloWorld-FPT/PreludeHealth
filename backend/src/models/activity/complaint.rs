use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use crate::models::{Account, Patient};

#[model]
pub struct Complaint {
    pub id: Uuid,
    pub account_id: Option<i64>,
    pub patient_id: Option<Uuid>,
    pub sender_name: String,
    pub sender_phone: Option<String>,
    pub channel: String,
    pub category: String,
    pub content: String,
    pub received_by: Option<i64>,
    pub received_at: Timestamp,
    pub acknowledged_at: Option<Timestamp>,
    pub due_on: Date,
    pub extended_to: Option<Date>,
    pub extension_reason: Option<String>,
    pub assigned_to: Option<i64>,
    pub status: String,
    pub answer: Option<String>,
    pub answered_by: Option<i64>,
    pub answered_at: Option<Timestamp>,

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to(foreign_key = "received_by")]
    pub receiver: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "assigned_to")]
    pub assignee: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "answered_by")]
    pub answerer: BelongsTo<Option<Account>>,
}
