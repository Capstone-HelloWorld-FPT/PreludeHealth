use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use crate::models::{Account, Alert, Patient, TreatmentEpisode};

#[model]
pub struct ContactAttempt {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub episode_id: Option<Uuid>,
    pub alert_id: Option<Uuid>,
    pub called_by: i64,
    pub called_at: Timestamp,
    pub phone: Option<String>,
    pub answered_by: Option<String>,
    pub result: String,
    pub note: Option<String>,
    pub next_call_on: Option<Date>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
    #[belongs_to]
    pub alert: BelongsTo<Option<Alert>>,
    #[belongs_to(foreign_key = "called_by")]
    pub caller: BelongsTo<Account>,
}
