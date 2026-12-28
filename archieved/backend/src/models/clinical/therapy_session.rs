use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, CancelReason, Therapist, TherapyOrder, TreatmentEpisode, WorkShift};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SessionStatus {
    Booked,
    CheckedIn,
    Recorded,
    NotDone,
    Missed,
    Cancelled,
}

/// A session at the clinic. The patient's own exercises are `ExerciseSession`s.
#[model]
pub struct TherapySession {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub order_id: Uuid,
    pub therapist_id: i64,
    pub covering_therapist_id: Option<i64>,
    pub shift_id: Uuid,
    pub starts_at: Timestamp,
    pub ends_at: Timestamp,
    pub status: SessionStatus,
    #[default]
    pub is_assessment_only: bool,
    pub checked_in_at: Option<Timestamp>,
    pub systolic: Option<i16>,
    pub diastolic: Option<i16>,
    pub pulse: Option<i16>,
    pub precheck_severity: Option<String>,
    pub not_done_reason: Option<String>,
    pub note: Option<String>,
    pub cancelled_by: Option<i64>,
    pub cancelled_at: Option<Timestamp>,
    pub cancel_reason: Option<CancelReason>,
    pub cancel_note: Option<String>,
    pub replaces_session_id: Option<Uuid>,
    pub created_by: i64,

    #[belongs_to]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to]
    pub order: BelongsTo<TherapyOrder>,
    #[belongs_to(owner_key = "account_id")]
    pub therapist: BelongsTo<Therapist>,
    #[belongs_to(owner_key = "account_id")]
    pub covering_therapist: BelongsTo<Option<Therapist>>,
    #[belongs_to]
    pub shift: BelongsTo<WorkShift>,
    #[belongs_to(foreign_key = "cancelled_by")]
    pub canceller: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub replaces_session: BelongsTo<Option<TherapySession>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
