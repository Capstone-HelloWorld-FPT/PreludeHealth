use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Doctor, RoadmapVersion, Therapist, TherapyType, TreatmentEpisode};

/// A doctor's order for therapy or an assessment.
#[model]
pub struct TherapyOrder {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub doctor_id: i64,
    pub roadmap_version_id: Option<Uuid>,
    pub kind: String,
    pub skill: TherapyType,
    pub session_count: Option<i16>,
    pub preferred_therapist_id: Option<i64>,
    pub status: String,
    #[default]
    pub created_at: Timestamp,
    pub ended_at: Option<Timestamp>,

    #[belongs_to]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(owner_key = "account_id")]
    pub doctor: BelongsTo<Doctor>,
    #[belongs_to]
    pub roadmap_version: BelongsTo<Option<RoadmapVersion>>,
    #[belongs_to(owner_key = "account_id")]
    pub preferred_therapist: BelongsTo<Option<Therapist>>,
}
