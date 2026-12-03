use laravel::auth::{Access, policy};
use laravel::model::model;
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Role, User};
use crate::services::permissions::{self, NodePattern, Permission, PermissionContext};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SubjectType {
    User,
    Role,
}

/// Who a permission node is set on (or an audit entry is about).
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Subject {
    User(i64),
    Role(i64),
}

impl Subject {
    pub const fn kind(self) -> SubjectType {
        match self {
            Self::User(_) => SubjectType::User,
            Self::Role(_) => SubjectType::Role,
        }
    }

    pub const fn id(self) -> i64 {
        match self {
            Self::User(id) | Self::Role(id) => id,
        }
    }
}

impl From<&User> for Subject {
    fn from(user: &User) -> Self {
        Self::User(user.id)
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
            SubjectType::User => Subject::User(self.subject_id),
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
    pub async fn view_catalog(user: &User) -> laravel::Result<Access> {
        permissions::require_any(
            user,
            &[
                Permission::RolesView,
                Permission::UsersView,
                Permission::UsersPermissionsManage,
            ],
            "You do not have permission to view the permission catalog.",
        )
        .await
    }

    pub async fn view_user_permissions(user: &User, _target: &User) -> laravel::Result<Access> {
        permissions::require_any(
            user,
            &[Permission::UsersView, Permission::UsersPermissionsManage],
            "You do not have permission to view user permissions.",
        )
        .await
    }

    pub async fn manage_user_permissions(user: &User, target: &User) -> laravel::Result<Access> {
        let access = permissions::require_any(
            user,
            &[Permission::UsersPermissionsManage],
            "You do not have permission to manage user permissions.",
        )
        .await?;

        Ok(untouchable_if_super_admin(access, target))
    }

    pub async fn manage_user_roles(user: &User, target: &User) -> laravel::Result<Access> {
        let access = permissions::require_any(
            user,
            &[Permission::UsersRolesManage],
            "You do not have permission to manage user roles.",
        )
        .await?;

        Ok(untouchable_if_super_admin(access, target))
    }
}

// Checked after the actor's own permission, so only people who may manage users learn who is one...
fn untouchable_if_super_admin(access: Access, target: &User) -> Access {
    if access.allowed() && target.is_super_admin() {
        Access::deny("Super admins are set by the server's configuration and can't be changed here.")
    } else {
        access
    }
}
