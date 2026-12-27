use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::Account;

/// A question no source answers, stored without anything that identifies the patient.
#[model]
pub struct UnansweredQuestion {
    pub id: Uuid,
    pub question_redacted: String,
    pub status: String,
    pub curator_id: Option<i64>,
    pub note: Option<String>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub curator: BelongsTo<Option<Account>>,
}
