use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum StrokeType {
    Ischemic,
    Hemorrhagic,
    Unknown,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum AffectedSide {
    Left,
    Right,
    Bilateral,
}

#[model]
pub struct ClinicalRecord {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub diagnosis: String,
    pub stroke_type: Option<StrokeType>,
    pub affected_side: Option<AffectedSide>,
    pub onset_date: Option<Date>,
    #[default]
    pub onset_estimated: bool,
    pub medical_history: Option<String>,
    pub created_by: i64,
    #[default]
    pub updated_at: Timestamp,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
