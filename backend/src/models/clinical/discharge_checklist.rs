use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::TreatmentEpisode;

/// One item to settle before discharge, once per episode.
#[model]
pub struct DischargeChecklist {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub item_code: String,
    #[default]
    pub is_done: bool,
    pub missing_reason: Option<String>,
    pub checked_at: Option<Timestamp>,

    #[belongs_to(foreign_key = "episode_id")]
    pub episode: BelongsTo<TreatmentEpisode>,
}
