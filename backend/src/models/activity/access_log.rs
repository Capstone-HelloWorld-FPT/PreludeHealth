use std::net::IpAddr;

use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Patient};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum AccessResult {
    Allowed,
    Denied,
}

/// Who opened or tried to open patient data. Rows are only ever added.
#[model]
pub struct AccessLog {
    pub id: Uuid,
    pub account_id: Option<i64>,
    pub patient_id: Option<Uuid>,
    pub actor_role: String,
    pub action: String,
    pub result: AccessResult,
    pub permission_version: Option<i32>,
    pub ip_address: Option<IpAddr>,
    pub device: Option<String>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
}
