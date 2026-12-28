use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Doctor, Patient, TreatmentEpisode};

#[model]
pub struct Alert {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub episode_id: Option<Uuid>,
    pub source: String,
    pub severity: String,
    pub sign_code: Option<String>,
    pub status: String,
    pub assigned_doctor_id: Option<i64>,
    pub accept_due_at: Option<Timestamp>,
    pub result_due_at: Option<Timestamp>,
    pub accepted_at: Option<Timestamp>,
    pub result: Option<String>,
    pub result_note: Option<String>,
    pub closed_by: Option<i64>,
    pub closed_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
    #[belongs_to(owner_key = "account_id")]
    pub assigned_doctor: BelongsTo<Option<Doctor>>,
    #[belongs_to(foreign_key = "closed_by", owner_key = "account_id")]
    pub closer: BelongsTo<Option<Doctor>>,
}
