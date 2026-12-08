use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Doctor, Patient, Receptionist};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum VisitStatus {
    Scheduled,
    Completed,
    Cancelled,
    Missed,
}

#[model]
pub struct FollowUpVisit {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub doctor_id: i64,
    pub receptionist_id: i64,
    pub scheduled_at: Timestamp,
    pub status: VisitStatus,
    pub note: Option<String>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Doctor>,
    #[belongs_to(owner_key = "account_id")]
    pub receptionist: BelongsTo<Receptionist>,
}
