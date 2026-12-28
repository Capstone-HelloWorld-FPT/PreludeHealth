use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, ClinicalRecord, Doctor, TherapyOrder, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RehabStage {
    Acute,
    Subacute,
    Chronic,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum StageSource {
    /// Derived from the NIHSS, mRS and Barthel scores.
    Auto,
    /// Set by a clinician, with `override_reason`.
    Manual,
}

/// A staging assessment. Each one is a new row, so the history of stages stays intact.
#[model]
pub struct Condition {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub nihss: Option<i16>,
    pub mrs: Option<i16>,
    pub barthel: Option<i16>,
    pub stage: RehabStage,
    pub stage_source: StageSource,
    pub override_reason: Option<String>,
    pub created_by: i64,
    #[default]
    pub recorded_at: Timestamp,
    pub clinical_record_id: Option<Uuid>,
    pub order_id: Option<Uuid>,
    pub fim: Option<i16>,
    pub clinical_stage: Option<String>,
    pub clinical_stage_status: Option<String>,
    pub confirmed_by: Option<i64>,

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
