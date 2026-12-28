use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::Account;

/// A warning or a lock for breaking the rules, and who lifted it.
#[model]
pub struct AccountViolation {
    pub id: Uuid,
    pub account_id: i64,
    pub kind: String,
    pub reason: String,
    pub evidence: String,
    pub recorded_by: i64,
    #[default]
    pub created_at: Timestamp,
    pub unlocked_by: Option<i64>,
    pub unlocked_at: Option<Timestamp>,
    pub unlock_reason: Option<String>,

    #[belongs_to]
    pub account: BelongsTo<Account>,
    #[belongs_to(foreign_key = "recorded_by")]
    pub recorder: BelongsTo<Account>,
    #[belongs_to(foreign_key = "unlocked_by")]
    pub unlocker: BelongsTo<Option<Account>>,
}
