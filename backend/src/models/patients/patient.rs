use laravel::crypt::Encrypted;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Receptionist};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ProfileStatus {
    Draft,
    Active,
    Archived,
}

/// A patient's name, phone, date of birth and sex live on their account.
#[model]
pub struct Patient {
    pub id: Uuid,
    pub account_id: i64,
    pub created_by: i64,
    #[serde(skip)]
    pub national_id_enc: Option<Encrypted<String>>,
    /// Looks the national ID up and keeps it unique without decrypting every row.
    #[serde(skip)]
    pub national_id_hash: Option<String>,
    pub address: Option<String>,
    pub profile_status: ProfileStatus,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub account: BelongsTo<Account>,
    #[belongs_to(foreign_key = "created_by", owner_key = "account_id")]
    pub creator: BelongsTo<Receptionist>,
}
