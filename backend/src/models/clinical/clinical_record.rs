use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::{Date, Time};
use serde::{Deserialize, Serialize};

use crate::models::{Account, StoredFile, TreatmentEpisode, Visit};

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
    #[default]
    pub version_no: i32,
    pub visit_id: Option<Uuid>,
    #[default]
    pub is_stroke: bool,
    pub onset_time: Option<Time>,
    #[default]
    pub is_new_stroke_suspected: bool,
    pub is_outpatient_fit: Option<bool>,
    pub outpatient_fit_reason: Option<String>,
    pub comorbidities: Option<String>,
    pub current_medicines: Option<String>,
    pub discharge_paper_file_id: Option<Uuid>,
    pub discharge_paper_issuer: Option<String>,
    pub discharge_paper_date: Option<Date>,
    pub discharge_paper_missing_reason: Option<String>,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
    #[belongs_to]
    pub visit: BelongsTo<Option<Visit>>,
    #[belongs_to]
    pub discharge_paper_file: BelongsTo<Option<StoredFile>>,
}
