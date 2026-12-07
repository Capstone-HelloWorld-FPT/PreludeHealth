use laravel::model::{BelongsTo, model};
use laravel::time::Timestamp;

use crate::models::Account;

#[model]
pub struct EmailVerificationCode {
    pub id: i64,
    pub account_id: i64,
    #[serde(skip)]
    pub code_hash: String,
    #[default]
    pub attempts: i32,
    pub expires_at: Timestamp,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}
