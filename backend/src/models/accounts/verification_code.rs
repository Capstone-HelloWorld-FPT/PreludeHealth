use laravel::model::{BelongsTo, model};
use laravel::time::Timestamp;

use crate::models::Account;

#[model]
pub struct VerificationCode {
    pub id: i64,
    pub account_id: Option<i64>,
    /// What the code proves, such as `verify_email`. A code never counts for another purpose.
    #[default]
    pub purpose: String,
    #[serde(skip)]
    pub code_hash: String,
    #[default]
    pub attempts: i32,
    pub expires_at: Timestamp,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
    pub phone: Option<String>,

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
}
