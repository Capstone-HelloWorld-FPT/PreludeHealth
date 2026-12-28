use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use serde::{Deserialize, Serialize};

use crate::models::Account;

/// Staff profiles share their account's key. Roles still decide what each account may do; these
/// rows only hold what each job needs to record.
#[model]
pub struct Doctor {
    #[key]
    pub account_id: i64,
    pub max_patients: Option<i16>,
    #[default]
    pub employment_type: String,
    #[default]
    pub is_department_head: bool,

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
    pub max_patients: Option<i16>,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}

/// A therapist may hold several skills, one row each.
#[model]
pub struct TherapistSkill {
    pub id: Uuid,
    pub therapist_id: i64,
    pub skill: TherapyType,

    #[belongs_to(owner_key = "account_id")]
    pub therapist: BelongsTo<Therapist>,
}
