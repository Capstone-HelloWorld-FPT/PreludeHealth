use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Patient, Representative, StoredFile};

/// One version of the terms for a purpose, such as data processing. A new version is a new row.
#[model]
pub struct Term {
    pub id: Uuid,
    pub purpose_code: String,
    pub version: String,
    #[default]
    pub is_required: bool,
    pub content: String,
    pub effective_from: Date,
    pub change_summary: Option<String>,
    pub published_by: Option<i64>,
    pub published_at: Option<Timestamp>,

    #[belongs_to(foreign_key = "published_by")]
    pub publisher: BelongsTo<Option<Account>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ConsentDecision {
    Accepted,
    Declined,
    Withdrawn,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ConsentMethod {
    App,
    Paper,
    Verbal,
}

/// Consents are only ever added: a new decision is a new row, so the history stays intact.
#[model]
pub struct Consent {
    pub id: Uuid,
    pub patient_id: Option<Uuid>,
    pub account_id: Option<i64>,
    pub term_id: Uuid,
    pub decision: ConsentDecision,
    pub method: ConsentMethod,
    #[default]
    pub decided_at: Timestamp,
    pub representative_id: Option<Uuid>,
    pub assisted_by: Option<i64>,
    pub evidence_file_id: Option<Uuid>,

    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub term: BelongsTo<Term>,
    #[belongs_to]
    pub representative: BelongsTo<Option<Representative>>,
    #[belongs_to(foreign_key = "assisted_by")]
    pub assistant: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub evidence_file: BelongsTo<Option<StoredFile>>,
}
