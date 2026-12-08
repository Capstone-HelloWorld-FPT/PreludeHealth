use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Caregiver, Patient};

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
pub struct PatientConsent {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub term_id: Uuid,
    pub decision: ConsentDecision,
    pub method: ConsentMethod,
    #[default]
    pub decided_at: Timestamp,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub term: BelongsTo<Term>,
}

#[model]
pub struct CaregiverConsent {
    pub id: Uuid,
    pub caregiver_id: i64,
    pub term_id: Uuid,
    pub decision: ConsentDecision,
    pub method: ConsentMethod,
    #[default]
    pub decided_at: Timestamp,

    #[belongs_to(owner_key = "account_id")]
    pub caregiver: BelongsTo<Caregiver>,
    #[belongs_to]
    pub term: BelongsTo<Term>,
}
