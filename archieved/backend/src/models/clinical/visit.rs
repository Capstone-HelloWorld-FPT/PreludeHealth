use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Doctor, Patient, TreatmentEpisode, WorkShift};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum VisitStatus {
    Scheduled,
    Completed,
    Cancelled,
    Missed,
}

#[model]
pub struct Visit {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub doctor_id: i64,
    pub created_by: i64,
    pub scheduled_at: Option<Timestamp>,
    pub status: VisitStatus,
    pub note: Option<String>,
    pub episode_id: Option<Uuid>,
    #[default]
    pub visit_kind: String,
    pub planned_week: Option<Date>,
    pub tolerance_days: Option<i16>,
    pub shift_id: Option<Uuid>,
    pub ends_at: Option<Timestamp>,
    pub covering_doctor_id: Option<i64>,
    pub patient_choice: Option<String>,
    pub checked_in_at: Option<Timestamp>,
    pub cancelled_by: Option<i64>,
    pub cancelled_at: Option<Timestamp>,
    pub cancel_reason: Option<String>,
    pub replaces_visit_id: Option<Uuid>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Doctor>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
    #[belongs_to]
    pub shift: BelongsTo<Option<WorkShift>>,
    #[belongs_to(owner_key = "account_id")]
    pub covering_doctor: BelongsTo<Option<Doctor>>,
    #[belongs_to(foreign_key = "cancelled_by")]
    pub canceller: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub replaces_visit: BelongsTo<Option<Visit>>,
}
