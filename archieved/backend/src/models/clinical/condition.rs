use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, ClinicalRecord, Doctor, TherapyOrder, TreatmentEpisode};

/// How long ago the stroke began.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum TimeStage {
    /// Under 24 hours.
    Hyperacute,
    /// Up to 3 months.
    EarlyRecovery,
    /// Up to 6 months.
    LateRecovery,
    Chronic,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum StageSource {
    /// Counted from the onset.
    Auto,
    /// Set by a doctor, with `override_reason`.
    Override,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ClinicalStage {
    Flaccid,
    Spastic,
    Integration,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ClinicalStageStatus {
    /// Entered by a covering doctor; nothing changes until the main doctor confirms it.
    Proposed,
    Confirmed,
    Rejected,
}

/// A staging assessment. Each one is a new row, so the history of stages stays intact.
#[model]
pub struct Condition {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub nihss: Option<i16>,
    pub mrs: Option<i16>,
    pub barthel: Option<i16>,
    pub stage: Option<TimeStage>,
    pub stage_source: Option<StageSource>,
    pub override_reason: Option<String>,
    pub created_by: i64,
    #[default]
    pub recorded_at: Timestamp,
    pub clinical_record_id: Option<Uuid>,
    pub order_id: Option<Uuid>,
    pub fim: Option<i16>,
    pub clinical_stage: Option<ClinicalStage>,
    pub clinical_stage_status: Option<ClinicalStageStatus>,
    pub confirmed_by: Option<i64>,
    /// What the main doctor wrote when confirming or rejecting a proposed stage.
    pub clinical_stage_note: Option<String>,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
    #[belongs_to]
    pub clinical_record: BelongsTo<Option<ClinicalRecord>>,
    #[belongs_to]
    pub order: BelongsTo<Option<TherapyOrder>>,
    #[belongs_to(foreign_key = "confirmed_by", owner_key = "account_id")]
    pub confirmer: BelongsTo<Option<Doctor>>,
}
