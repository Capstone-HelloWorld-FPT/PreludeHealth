use laravel::crypt::Encrypted;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, BiologicalSex};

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
    pub first_name: Option<String>,
    pub middle_name: Option<String>,
    pub last_name: Option<String>,
    pub date_of_birth: Option<Date>,
    pub biological_sex: Option<BiologicalSex>,
    pub phone: Option<String>,
    pub email: Option<String>,
    pub nationality: Option<String>,
    pub id_type: Option<String>,
    #[serde(skip)]
    pub insurance_no_enc: Option<Encrypted<String>>,
    pub contact_name: Option<String>,
    pub contact_phone: Option<String>,
    pub visit_reason: Option<String>,
    #[default]
    pub is_pending_id: bool,
    #[default]
    pub is_pending_capacity: bool,
    #[default]
    pub version_no: i32,
    pub merged_into_id: Option<Uuid>,
    pub deceased_on: Option<Date>,

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
    #[belongs_to]
    pub merged_into: BelongsTo<Option<Patient>>,
}

impl Patient {
    pub fn full_name(&self) -> String {
        [&self.first_name, &self.middle_name, &self.last_name]
            .into_iter()
            .flatten()
            .map(|name| name.trim())
            .filter(|name| !name.is_empty())
            .collect::<Vec<_>>()
            .join(" ")
    }
}
