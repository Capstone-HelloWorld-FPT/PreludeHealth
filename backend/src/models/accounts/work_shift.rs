use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::{Date, Time};

use crate::models::{Account, Doctor};

#[model]
pub struct WorkShift {
    pub id: Uuid,
    pub account_id: i64,
    pub work_date: Date,
    pub period: String,
    pub starts_at: Time,
    pub ends_at: Time,
    pub slot_minutes: i16,
    pub slot_capacity: i16,
    pub status: String,
    #[default]
    pub no_conflict_confirmed: bool,
    pub confirmed_by: Option<i64>,
    pub confirmed_at: Option<Timestamp>,

    #[belongs_to]
    pub account: BelongsTo<Account>,
    #[belongs_to(foreign_key = "confirmed_by", owner_key = "account_id")]
    pub confirmer: BelongsTo<Option<Doctor>>,
}
