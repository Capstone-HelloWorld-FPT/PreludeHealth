use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use crate::models::{Doctor, StoredFile, TreatmentEpisode};

/// A request to end an episode, its approval and the signed summary.
#[model]
pub struct EpisodeClosure {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub reason: String,
    pub evidence: String,
    pub transferred_to: Option<String>,
    pub requested_by: i64,
    pub requested_at: Timestamp,
    pub due_on: Option<Date>,
    pub commitment_method: Option<String>,
    pub commitment_file_id: Option<Uuid>,
    pub commitment_signed_at: Option<Timestamp>,
    pub approver_id: Option<i64>,
    #[default]
    pub is_self_approved: bool,
    pub decision: Option<String>,
    pub decision_reason: Option<String>,
    pub decided_at: Option<Timestamp>,
    pub summary: Option<String>,
    pub summary_signed_by: Option<i64>,
    pub summary_signed_at: Option<Timestamp>,

    #[belongs_to]
    pub episode: BelongsTo<TreatmentEpisode>,
    #[belongs_to(foreign_key = "requested_by", owner_key = "account_id")]
    pub requester: BelongsTo<Doctor>,
    #[belongs_to]
    pub commitment_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to(owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
    #[belongs_to(foreign_key = "summary_signed_by", owner_key = "account_id")]
    pub summary_signer: BelongsTo<Option<Doctor>>,
}
