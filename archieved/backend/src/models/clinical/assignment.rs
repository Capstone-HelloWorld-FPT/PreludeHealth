use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Doctor, Therapist, TherapyOrder, TherapyType, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum AssignRole {
    Primary,
    Support,
}

/// Puts one doctor or one therapist (never both) on an episode. Only the end may change later.
#[model]
pub struct Assignment {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub doctor_id: Option<i64>,
    pub therapist_id: Option<i64>,
    pub assign_role: AssignRole,
    #[default]
    pub started_at: Timestamp,
    pub ended_at: Option<Timestamp>,
    pub end_reason: Option<String>,
    pub created_by: i64,
    pub order_id: Option<Uuid>,
    pub skill: Option<TherapyType>,
    pub approved_by: Option<i64>,
    pub handover_note: Option<String>,
    /// For scoring only: no treatment, and no place in the limit of one therapist per skill.
    #[default]
    pub is_assessment_only: bool,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Option<Doctor>>,
    #[belongs_to(owner_key = "account_id")]
    pub therapist: BelongsTo<Option<Therapist>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
    #[belongs_to]
    pub order: BelongsTo<Option<TherapyOrder>>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
}
