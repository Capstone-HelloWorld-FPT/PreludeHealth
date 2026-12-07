use laravel::auth::{Access, policy};
use laravel::model::model;
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::models::{Account, SubjectType};
use crate::services::permissions::{self, Permission};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
pub enum AuditAction {
    #[serde(rename = "role.created")]
    RoleCreated,
    #[serde(rename = "role.updated")]
    RoleUpdated,
    #[serde(rename = "role.deleted")]
    RoleDeleted,
    #[serde(rename = "role.permission.upserted")]
    RolePermissionUpserted,
    #[serde(rename = "role.permission.deleted")]
    RolePermissionDeleted,
    #[serde(rename = "role.parent.attached")]
    RoleParentAttached,
    #[serde(rename = "role.parent.detached")]
    RoleParentDetached,
    #[serde(rename = "account.permission.upserted")]
    AccountPermissionUpserted,
    #[serde(rename = "account.permission.deleted")]
    AccountPermissionDeleted,
    #[serde(rename = "account.role.assigned")]
    AccountRoleAssigned,
    #[serde(rename = "account.role.removed")]
    AccountRoleRemoved,
}

#[model]
pub struct PermissionAuditLog {
    pub id: i64,
    pub actor_id: Option<i64>,
    pub action: AuditAction,
    pub target_type: SubjectType,
    pub target_id: i64,
    #[default]
    pub metadata: Value,
    #[default]
    pub created_at: Timestamp,
}

pub struct AuditLogPolicy;

#[policy]
impl AuditLogPolicy {
    pub async fn view_any(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::AuditLogsView],
            "You do not have permission to view the audit log.",
        )
        .await
    }
}
