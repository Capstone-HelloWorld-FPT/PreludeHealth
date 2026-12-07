use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::Patient;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum EpisodeStatus {
    Admitted,
    Discharged,
    Cancelled,
}

/// One stay for one condition, from admission to discharge.
#[model]
pub struct TreatmentEpisode {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub condition_code: String,
    pub status: EpisodeStatus,
    pub admitted_at: Timestamp,
    pub discharged_at: Option<Timestamp>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
}
