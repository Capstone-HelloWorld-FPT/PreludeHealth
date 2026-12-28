use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Patient};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum BookingKind {
    Visit,
    TherapySession,
}

/// A patient waiting for a free slot between two days.
#[model]
pub struct SlotWaitlistEntry {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub kind: BookingKind,
    pub wanted_from: Date,
    pub wanted_until: Date,
    pub created_by: i64,
    #[default]
    pub created_at: Timestamp,
    pub ended_at: Option<Timestamp>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
