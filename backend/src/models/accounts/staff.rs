use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

use crate::models::Account;

/// Staff profiles share their account's key. Roles still decide what each account may do; these
/// rows only hold what each job needs to record.
#[model]
pub struct Manager {
    #[key]
    pub account_id: i64,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}

#[model]
pub struct Receptionist {
    #[key]
    pub account_id: i64,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}

#[model]
pub struct Curator {
    #[key]
    pub account_id: i64,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}

#[model]
pub struct Doctor {
    #[key]
    pub account_id: i64,
    pub license_no: String,
    pub max_patients: i16,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
pub enum TherapyType {
    #[serde(rename = "pt")]
    Physical,
    #[serde(rename = "ot")]
    Occupational,
    #[serde(rename = "st")]
    Speech,
}

#[model]
pub struct Therapist {
    #[key]
    pub account_id: i64,
    pub therapy_type: TherapyType,
    pub max_patients: i16,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}
