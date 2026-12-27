use std::net::IpAddr;

use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::models::{Account, Doctor, Patient, TreatmentEpisode};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum AccessResult {
    Allowed,
    Denied,
}

/// Who opened, changed or tried to open patient data. The database refuses updates and deletes.
///
/// Write rows through [`crate::services::audit`].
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
    pub episode_id: Option<Uuid>,
    pub entity_type: Option<String>,
    pub entity_id: Option<String>,
    /// The department head this account stood in for.
    pub acting_for_id: Option<i64>,
    #[default]
    pub metadata: Value,
    /// When it happened. `created_at` is when the server wrote it down.
    pub occurred_at: Option<Timestamp>,

    #[belongs_to]
    pub account: BelongsTo<Option<Account>>,
    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
    #[belongs_to(owner_key = "account_id")]
    pub acting_for: BelongsTo<Option<Doctor>>,
}
