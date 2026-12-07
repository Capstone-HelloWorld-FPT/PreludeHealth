use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, TreatmentEpisode};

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

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
