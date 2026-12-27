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
