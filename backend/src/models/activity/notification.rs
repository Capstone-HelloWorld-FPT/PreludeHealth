use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::Account;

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

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
}
