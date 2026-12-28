use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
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
    pub continues_episode_id: Option<Uuid>,
    pub home_follow_until: Option<Date>,
    pub hospitalized_at: Option<Timestamp>,
    pub hospital_name: Option<String>,
    pub next_call_on: Option<Date>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub continues_episode: BelongsTo<Option<TreatmentEpisode>>,
}

impl TreatmentEpisode {
    /// Whether treatment goes on now: neither closed nor interrupted by a hospital stay.
    pub fn is_active(&self) -> bool {
        self.status == EpisodeStatus::Admitted && self.hospitalized_at.is_none()
    }
}
