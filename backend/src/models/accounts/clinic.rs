use laravel::auth::{Access, policy};
use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde_json::Value;

use crate::models::{Account, Area};
use crate::services::heads;
use crate::services::permissions::{self, Permission};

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

pub struct ClinicSettingPolicy;

#[policy]
impl ClinicSettingPolicy {
    pub async fn view_any(account: &Account) -> laravel::Result<Access> {
        let access = Self::update_clinical(account).await?;
        if access.allowed() {
            return Ok(access);
        }

        Self::update_technical(account).await
    }

    /// Only whoever acts as the department head now. Administrators can't.
    pub async fn update_clinical(account: &Account) -> laravel::Result<Access> {
        let is_head = permissions::session_area() == Area::Work && heads::acting(account.id).await?.is_some();

        Ok(if is_head {
            Access::allow()
        } else {
            Access::deny("Only the department head may change this setting.")
        })
    }

    pub async fn update_technical(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::ClinicSettingsManage],
            "You do not have permission to manage the clinic's settings.",
        )
        .await
    }
}
