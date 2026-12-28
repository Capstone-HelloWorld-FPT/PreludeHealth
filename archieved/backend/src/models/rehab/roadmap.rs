use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{ClinicalRecord, Condition, Doctor, Technique, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RoadmapPhase {
    Inpatient,
    Outpatient,
    Home,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RoadmapVersionStatus {
    Draft,
    PendingApproval,
    Approved,
    Rejected,
    Superseded,
}

/// An episode's roadmap for one phase at one point. A change is a new version; only its approval may change later.
#[model]
pub struct RoadmapVersion {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub phase: RoadmapPhase,
    pub version_no: i32,
    pub status: RoadmapVersionStatus,
    pub reason: Option<String>,
    pub approved_by: Option<i64>,
    pub approved_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,
    #[default]
    pub source: String,
    pub ai_model: Option<String>,
    pub clinical_record_id: Option<Uuid>,
    pub condition_id: Option<Uuid>,
    pub based_on_version_id: Option<Uuid>,
    pub created_by: Option<i64>,
    pub needs_review_at: Option<Timestamp>,
    pub paused_at: Option<Timestamp>,
    pub pause_reason: Option<String>,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub clinical_record: BelongsTo<Option<ClinicalRecord>>,
    #[belongs_to]
    pub condition: BelongsTo<Option<Condition>>,
    #[belongs_to]
    pub based_on_version: BelongsTo<Option<RoadmapVersion>>,
    #[belongs_to(foreign_key = "created_by", owner_key = "account_id")]
    pub creator: BelongsTo<Option<Doctor>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RoadmapItemLabel {
    New,
    Kept,
    Changed,
}

#[model]
pub struct RoadmapItem {
    pub id: Uuid,
    pub roadmap_version_id: Uuid,
    pub title: String,
    pub content: String,
    pub label: RoadmapItemLabel,
    pub sort_order: i32,
    pub frequency: Option<String>,
    pub stop_signs: Option<String>,
    #[default]
    pub is_home: bool,
    pub technique_id: Option<Uuid>,
    pub home_days: Option<String>,
    pub home_times_per_day: Option<i16>,
    pub fit_group: Option<String>,
    pub group_reason: Option<String>,
    pub origin: Option<String>,
    pub safety_note: Option<String>,

    #[belongs_to]
    pub roadmap_version: BelongsTo<RoadmapVersion>,
    #[belongs_to]
    pub technique: BelongsTo<Option<Technique>>,
}
