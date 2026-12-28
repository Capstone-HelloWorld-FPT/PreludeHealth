use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Doctor, Patient, TherapyOrder, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RequestKind {
    ChangeDoctor,
    ChangeTherapist,
    /// A patient waiting until some doctor has room.
    DoctorWaitlist,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RequestStatus {
    Pending,
    Approved,
    Rejected,
}

/// A request to change staff, or a place on the waiting list.
#[model]
pub struct AssignmentRequest {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub episode_id: Option<Uuid>,
    pub order_id: Option<Uuid>,
    pub kind: RequestKind,
    pub reason: String,
    pub status: RequestStatus,
    pub requested_by: i64,
    pub decided_by: Option<i64>,
    pub decision_reason: Option<String>,
    pub expires_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,
    pub decided_at: Option<Timestamp>,
    pub from_account_id: Option<i64>,
    pub to_account_id: Option<i64>,
    pub handover_note: Option<String>,
    pub handover_by: Option<i64>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
    #[belongs_to]
    pub order: BelongsTo<Option<TherapyOrder>>,
    #[belongs_to(foreign_key = "requested_by")]
    pub requester: BelongsTo<Account>,
    #[belongs_to(foreign_key = "decided_by", owner_key = "account_id")]
    pub decider: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub from_account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub to_account: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "handover_by")]
    pub handover_writer: BelongsTo<Option<Account>>,
}
