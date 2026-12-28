use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, DocumentSection, Patient, RoadmapItem, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum DetailLevel {
    Basic,
    Detailed,
}

/// A question asked to the AI and its answer.
#[model(table = "qa_histories")]
pub struct QaHistory {
    pub id: Uuid,
    pub account_id: i64,
    pub question: String,
    pub answer: Option<String>,
    pub detail_level: DetailLevel,
    #[default]
    pub has_source: bool,
    #[default]
    pub asked_at: Timestamp,
    pub patient_id: Option<Uuid>,
    pub episode_id: Option<Uuid>,

    #[belongs_to]
    pub account: BelongsTo<Account>,
    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
}

/// Where a roadmap item or an answer (exactly one of them) comes from in a guideline.
#[model]
pub struct Citation {
    pub id: Uuid,
    pub section_id: Uuid,
    pub roadmap_item_id: Option<Uuid>,
    pub qa_id: Option<Uuid>,
    pub quote: String,
    pub page: Option<i32>,

    #[belongs_to(foreign_key = "section_id")]
    pub section: BelongsTo<DocumentSection>,
    #[belongs_to]
    pub roadmap_item: BelongsTo<Option<RoadmapItem>>,
    #[belongs_to(foreign_key = "qa_id")]
    pub qa: BelongsTo<Option<QaHistory>>,
}
