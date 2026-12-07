use laravel::auth::{Access, policy};
use laravel::model::model;
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Role};
use crate::services::permissions::{self, NodePattern, Permission, PermissionContext};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SubjectType {
    Account,
    Role,
}

/// Who a permission node is set on (or an audit entry is about).
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Subject {
    Account(i64),
    Role(i64),
}

impl Subject {
    pub const fn kind(self) -> SubjectType {
        match self {
            Self::Account(_) => SubjectType::Account,
            Self::Role(_) => SubjectType::Role,
        }
    }

    pub const fn id(self) -> i64 {
        match self {
            Self::Account(id) | Self::Role(id) => id,
        }
    }
}

impl From<&Account> for Subject {
    fn from(account: &Account) -> Self {
        Self::Account(account.id)
    }
}

impl From<&Role> for Subject {
    fn from(role: &Role) -> Self {
        Self::Role(role.id)
    }
}

#[model]
pub struct PermissionNode {
    pub id: i64,
    pub subject_type: SubjectType,
    pub subject_id: i64,
    pub node: NodePattern,
    #[default]
    pub allowed: bool,
    #[default]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl PermissionNode {
    pub const fn subject(&self) -> Subject {
        match self.subject_type {
            SubjectType::Account => Subject::Account(self.subject_id),
            SubjectType::Role => Subject::Role(self.subject_id),
        }
    }

    pub async fn of(subject: Subject) -> laravel::Result<Vec<Self>> {
        Self::query()
            .filter(Self::subject_type.eq(subject.kind()) & Self::subject_id.eq(subject.id()))
            .order_by(Self::id.asc())
            .get()
            .await
    }
}

pub struct PermissionPolicy;

#[policy]
impl PermissionPolicy {
    pub async fn view_catalog(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[
                Permission::RolesView,
                Permission::AccountsView,
                Permission::AccountsPermissionsManage,
            ],
            "You do not have permission to view the permission catalog.",
        )
        .await
    }

    pub async fn view_account_permissions(account: &Account, _target: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::AccountsView, Permission::AccountsPermissionsManage],
            "You do not have permission to view account permissions.",
        )
        .await
    }

    pub async fn manage_account_permissions(account: &Account, target: &Account) -> laravel::Result<Access> {
        let access = permissions::require_any(
            account,
            &[Permission::AccountsPermissionsManage],
            "You do not have permission to manage account permissions.",
        )
        .await?;

        Ok(untouchable_if_super_admin(access, target))
    }

    pub async fn manage_account_roles(account: &Account, target: &Account) -> laravel::Result<Access> {
        let access = permissions::require_any(
            account,
            &[Permission::AccountsRolesManage],
            "You do not have permission to manage account roles.",
        )
        .await?;

        Ok(untouchable_if_super_admin(access, target))
    }
}

// Checked after the actor's own permission, so only people who may manage accounts learn who is one...
fn untouchable_if_super_admin(access: Access, target: &Account) -> Access {
    if access.allowed() && target.is_super_admin() {
        Access::deny("Super admins are set by the server's configuration and can't be changed here.")
    } else {
        access
    }
}
