use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Doctor, TherapySession};

#[model]
pub struct IncidentReport {
    pub id: Uuid,
    pub therapy_session_id: Option<Uuid>,
    pub reported_by: i64,
    pub occurred_at: Timestamp,
    pub place: String,
    pub description: String,
    pub initial_severity: String,
    pub affected_person: Option<String>,
    pub handling: Option<String>,
    #[default]
    pub is_patient_informed: bool,
    pub witness: Option<String>,
    pub harm_level: Option<String>,
    pub incident_group: Option<String>,
    pub cause_group: Option<String>,
    pub prevention: Option<String>,
    pub reviewed_by: Option<i64>,
    pub reviewed_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub therapy_session: BelongsTo<Option<TherapySession>>,
    #[belongs_to(foreign_key = "reported_by")]
    pub reporter: BelongsTo<Account>,
    #[belongs_to(foreign_key = "reviewed_by", owner_key = "account_id")]
    pub reviewer: BelongsTo<Option<Doctor>>,
}
