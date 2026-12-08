use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Doctor, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RoadmapPhase {
    Inpatient,
    Outpatient,
    Home,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RoadmapStatus {
    Active,
    Completed,
    Archived,
}

#[model]
pub struct Roadmap {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub phase: RoadmapPhase,
    pub status: RoadmapStatus,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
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

/// A roadmap's content at one point. A change is a new version; only its approval may change later.
#[model]
pub struct RoadmapVersion {
    pub id: Uuid,
    pub roadmap_id: Uuid,
    pub version_no: i32,
    pub status: RoadmapVersionStatus,
    pub reason: Option<String>,
    pub approved_by: Option<i64>,
    pub approved_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub roadmap: BelongsTo<Roadmap>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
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
    pub keep_reason: Option<String>,
    pub sort_order: i32,

    #[belongs_to]
    pub roadmap_version: BelongsTo<RoadmapVersion>,
}
