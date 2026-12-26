use laravel::crypt::Encrypted;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::Account;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ProfileStatus {
    Draft,
    Active,
    Archived,
}

#[model]
pub struct Patient {
    pub id: Uuid,
    pub account_id: Option<i64>,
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
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
