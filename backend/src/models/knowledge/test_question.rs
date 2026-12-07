use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Curator, Document};

/// A question a curator writes to check that the AI answers correctly from the guidelines.
#[model]
pub struct TestQuestion {
    pub id: Uuid,
    pub curator_id: i64,
    pub question: String,
    pub expected_answer: String,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to(owner_key = "account_id")]
    pub curator: BelongsTo<Curator>,
}

#[model]
pub struct TestResult {
    pub id: Uuid,
    pub document_id: Uuid,
    pub question_id: Uuid,
    pub passed: bool,
    pub actual_answer: String,
    #[default]
    pub run_at: Timestamp,

    #[belongs_to]
    pub document: BelongsTo<Document>,
    #[belongs_to(foreign_key = "question_id")]
    pub question: BelongsTo<TestQuestion>,
}
