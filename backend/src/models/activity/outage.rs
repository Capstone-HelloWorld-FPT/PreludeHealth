use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Doctor};

/// A system failure, when the clinic may work on paper.
#[model]
pub struct Outage {
    pub id: Uuid,
    pub kind: String,
    pub started_at: Timestamp,
    pub ended_at: Option<Timestamp>,
    pub paper_mode_at: Option<Timestamp>,
    pub paper_approved_by: Option<i64>,
    pub sheet_count: Option<i32>,
    pub closed_by: Option<i64>,
    pub closed_at: Option<Timestamp>,

    #[belongs_to(foreign_key = "paper_approved_by", owner_key = "account_id")]
    pub paper_approver: BelongsTo<Option<Doctor>>,
    #[belongs_to(foreign_key = "closed_by", owner_key = "account_id")]
    pub closer: BelongsTo<Option<Doctor>>,
}

/// A record entered from a paper sheet after an outage.
#[model]
pub struct BackfillEntry {
    pub id: Uuid,
    pub outage_id: Uuid,
    pub sheet_no: String,
    pub entity_type: String,
    pub entity_id: String,
    pub occurred_at: Timestamp,
    pub entered_at: Timestamp,
    pub entered_by: i64,

    #[belongs_to]
    pub outage: BelongsTo<Outage>,
    #[belongs_to(foreign_key = "entered_by")]
    pub enterer: BelongsTo<Account>,
}
