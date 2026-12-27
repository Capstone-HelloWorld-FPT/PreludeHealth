use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Patient, StoredFile};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum CaregiverLinkStatus {
    Pending,
    Active,
    Ended,
}

/// An invitation the patient hands a caregiver, then the link itself: the caregiver is set once
/// they use the one-time code.
#[model]
pub struct CaregiverLink {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub caregiver_id: Option<i64>,
    pub status: CaregiverLinkStatus,
    pub code: Option<String>,
    pub code_expires_at: Option<Timestamp>,
    pub code_used_at: Option<Timestamp>,
    pub linked_at: Option<Timestamp>,
    pub ended_at: Option<Timestamp>,
    pub end_reason: Option<String>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub caregiver: BelongsTo<Option<Account>>,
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
    #[default]
    pub can_view_schedule: bool,
    #[default]
    pub can_view_progress: bool,
    pub granted_by: Option<i64>,
    pub evidence_file_id: Option<Uuid>,

    #[belongs_to]
    pub link: BelongsTo<CaregiverLink>,
    #[belongs_to(foreign_key = "granted_by")]
    pub granter: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub evidence_file: BelongsTo<Option<StoredFile>>,
}
