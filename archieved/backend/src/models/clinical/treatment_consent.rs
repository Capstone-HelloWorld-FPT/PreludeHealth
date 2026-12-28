use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Doctor, Representative, RoadmapVersion, StoredFile, TreatmentEpisode};

/// A decision on a treatment plan, by the patient or someone acting for them.
#[model]
pub struct TreatmentConsent {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub roadmap_version_id: Option<Uuid>,
    pub explained_by: i64,
    pub decider_type: String,
    pub representative_id: Option<Uuid>,
    pub decider_doctor_id: Option<i64>,
    pub decision: String,
    pub reason: Option<String>,
    pub method: String,
    pub evidence_file_id: Option<Uuid>,
    pub decided_at: Timestamp,

    #[belongs_to]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to]
    pub roadmap_version: BelongsTo<Option<RoadmapVersion>>,
    #[belongs_to(foreign_key = "explained_by", owner_key = "account_id")]
    pub explainer: BelongsTo<Doctor>,
    #[belongs_to]
    pub representative: BelongsTo<Option<Representative>>,
    #[belongs_to(owner_key = "account_id")]
    pub decider_doctor: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub evidence_file: BelongsTo<Option<StoredFile>>,
}
