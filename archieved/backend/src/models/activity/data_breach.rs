use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Doctor};

/// A leak of personal data, and when each party was told.
#[model]
pub struct DataBreach {
    pub id: Uuid,
    pub detected_at: Timestamp,
    pub reported_by: i64,
    #[default]
    pub is_attack: bool,
    pub data_kinds: String,
    pub affected_count: Option<i32>,
    pub consequences: Option<String>,
    pub actions_taken: Option<String>,
    pub severity: Option<String>,
    pub concluded_by: Option<i64>,
    pub concluded_at: Option<Timestamp>,
    pub attack_reported_at: Option<Timestamp>,
    pub authority_notified_at: Option<Timestamp>,
    pub patients_notified_at: Option<Timestamp>,
    pub resolved_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,
    #[default]
    pub attack_reminders_sent: i16,
    #[default]
    pub authority_reminders_sent: i16,
    #[default]
    pub patient_reminders_sent: i16,

    #[belongs_to(foreign_key = "reported_by")]
    pub reporter: BelongsTo<Account>,
    #[belongs_to(foreign_key = "concluded_by", owner_key = "account_id")]
    pub concluder: BelongsTo<Option<Doctor>>,
}
