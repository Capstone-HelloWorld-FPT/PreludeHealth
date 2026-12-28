use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Doctor, Patient, TherapyOrder, TreatmentEpisode};

/// A request to change staff, or a place on the waiting list.
#[model]
pub struct AssignmentRequest {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub episode_id: Option<Uuid>,
    pub order_id: Option<Uuid>,
    pub kind: String,
    pub reason: String,
    pub status: String,
    pub requested_by: i64,
    pub decided_by: Option<i64>,
    pub decision_reason: Option<String>,
    pub expires_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,
    pub decided_at: Option<Timestamp>,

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
}
