use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use crate::models::{ClinicalRecord, Doctor, TreatmentEpisode};

#[model]
pub struct TreatmentGoal {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub clinical_record_id: Option<Uuid>,
    pub description: String,
    pub measure: String,
    pub review_on: Date,
    pub patient_wish: Option<String>,
    pub result: Option<String>,
    pub created_by: i64,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to]
    pub clinical_record: BelongsTo<Option<ClinicalRecord>>,
    #[belongs_to(foreign_key = "created_by", owner_key = "account_id")]
    pub creator: BelongsTo<Doctor>,
}
