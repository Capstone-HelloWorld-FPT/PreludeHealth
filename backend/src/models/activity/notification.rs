use laravel::db::Condition;
use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Patient};

#[model]
pub struct Notification {
    pub id: Uuid,
    pub account_id: Option<i64>,
    #[column("type")]
    pub kind: String,
    pub title: String,
    pub body: String,
    pub read_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,
    pub patient_id: Option<Uuid>,
    #[default]
    pub channel: String,
    pub sent_at: Option<Timestamp>,

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
}

impl Notification {
    /// What the account sees inside the app. Messages sent another way are only a record.
    pub fn in_app_of(account_id: i64) -> Condition {
        Self::account_id.eq(account_id) & Self::channel.eq("app")
    }
}

/// An SMS the test inbox kept instead of sending. It may hold a code, so it exists only where the data is made up.
#[model]
pub struct TestMessage {
    pub id: Uuid,
    pub phone: String,
    pub text: String,
    pub sent_at: Timestamp,
}
