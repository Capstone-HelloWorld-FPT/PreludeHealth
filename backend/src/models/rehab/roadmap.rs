use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{ClinicalRecord, Condition, Doctor, Technique, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RoadmapVersionStatus {
    Draft,
    Approved,
    Rejected,
    /// A draft whose examination or sources changed, so it can't be approved any more.
    Outdated,
    /// Was approved until a newer version replaced it.
    Archived,
}

/// An episode's roadmap at one point. A change is a new version; only its approval, pause and review may change later.
#[model]
pub struct RoadmapVersion {
    pub id: Uuid,
    pub episode_id: Uuid,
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
    /// The examination it rests on: the one it was drafted from, then the one checked at approval.
    pub clinical_record_id: Uuid,
    pub condition_id: Option<Uuid>,
    pub based_on_version_id: Option<Uuid>,
    pub created_by: Option<i64>,
    pub needs_review_at: Option<Timestamp>,
    pub paused_at: Option<Timestamp>,
    pub pause_reason: Option<String>,
    /// The version whose treatment consents also cover this one, because this one adds no technique or risk.
    pub consent_root_id: Option<Uuid>,
    /// The examination that paused it for a suspected new stroke; only a later one may resume it.
    pub paused_by_record_id: Option<Uuid>,
    pub review_reason: Option<String>,
    pub review_note: Option<String>,
    pub reviewed_at: Option<Timestamp>,
    #[default]
    pub reminders_sent: i16,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub clinical_record: BelongsTo<ClinicalRecord>,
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

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ItemGroup {
    Suitable,
    /// Switched on by the main doctor, with a note on how to stay safe.
    Caution,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ItemOrigin {
    Ai,
    Doctor,
}

#[model]
pub struct RoadmapItem {
    pub id: Uuid,
    pub roadmap_version_id: Uuid,
    pub title: String,
    /// Only the doctor writes it; approval needs it.
    pub dose: Option<String>,
    pub label: RoadmapItemLabel,
    pub sort_order: i32,
    pub frequency: Option<String>,
    pub stop_signs: Option<String>,
    #[default]
    pub is_home: bool,
    pub technique_id: Option<Uuid>,
    /// Days of the week from 1 for Monday to 7 for Sunday, separated by commas.
    pub home_days: Option<String>,
    pub home_times_per_day: Option<i16>,
    pub fit_group: Option<ItemGroup>,
    pub group_reason: Option<String>,
    pub origin: Option<ItemOrigin>,
    pub safety_note: Option<String>,
    pub home_support: Option<String>,
    pub home_stop_when: Option<String>,

    #[belongs_to]
    pub roadmap_version: BelongsTo<RoadmapVersion>,
    #[belongs_to]
    pub technique: BelongsTo<Option<Technique>>,
}
