use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, InviteCode, Patient};

#[model]
pub struct Caregiver {
    #[key]
    pub account_id: i64,
    pub otp_verified_at: Option<Timestamp>,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum CaregiverLinkStatus {
    Pending,
    Active,
    Ended,
}

#[model]
pub struct CaregiverLink {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub caregiver_id: i64,
    pub invite_code_id: Uuid,
    #[default]
    pub is_representative: bool,
    pub status: CaregiverLinkStatus,
    #[default]
    pub linked_at: Timestamp,
    pub ended_at: Option<Timestamp>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(owner_key = "account_id")]
    pub caregiver: BelongsTo<Caregiver>,
    #[belongs_to]
    pub invite_code: BelongsTo<InviteCode>,
}

/// What a caregiver may do for the patient. A change adds a new version instead of editing one.
#[model]
#[allow(clippy::struct_excessive_bools)] // One flag per permission, mirroring the table's columns.
pub struct CaregiverPermission {
    pub id: Uuid,
    pub link_id: Uuid,
    pub version_no: i32,
    #[default]
    pub can_view_record: bool,
    #[default]
    pub can_view_roadmap: bool,
    #[default]
    pub can_mark_exercise: bool,
    #[default]
    pub can_ask_ai: bool,
    pub valid_until: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub link: BelongsTo<CaregiverLink>,
}
