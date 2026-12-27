use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde_json::Value;

use crate::models::Account;

/// One version of a setting. A change is a new row.
#[model]
pub struct ClinicSetting {
    pub id: Uuid,
    pub setting_key: String,
    pub version_no: i32,
    pub value: Value,
    pub reason: Option<String>,
    pub changed_by: i64,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to(foreign_key = "changed_by")]
    pub changer: BelongsTo<Account>,
}

#[model]
pub struct ClinicClosure {
    pub id: Uuid,
    pub closed_on: Date,
    pub period: String,
    pub kind: String,
    pub note: Option<String>,
    pub created_by: i64,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}
