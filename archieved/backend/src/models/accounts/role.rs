use laravel::auth::{Access, policy};
use laravel::model::{Faker, IntoCreate, create, factory, model};
use laravel::time::Timestamp;

use crate::models::Account;
use crate::services::permissions::{self, Permission, PermissionContext};

#[model]
pub struct Role {
    pub id: i64,
    pub name: String,
    pub display_name: String,
    pub description: Option<String>,
    #[default]
    pub weight: i32,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl Role {
    /// The name of the role every account holds implicitly. Created by a migration.
    pub const DEFAULT: &str = "account";

    pub fn is_default(&self) -> bool {
        self.name == Self::DEFAULT
    }
}

/// `role_id` inherits every permission of `parent_role_id`, narrowed to `context` until `expires_at`.
#[model]
pub struct RoleParent {
    pub id: i64,
    pub role_id: i64,
    pub parent_role_id: i64,
    #[default]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

/// An account holds a role's permissions, narrowed to `context` until `expires_at`.
#[model]
pub struct AccountRole {
    pub id: i64,
    pub account_id: i64,
    pub role_id: i64,
    #[default]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

pub struct RolePolicy;

#[policy]
impl RolePolicy {
    pub async fn view_any(account: &Account) -> laravel::Result<Access> {
        Self::require(account, Permission::RolesView).await
    }

    pub async fn view(account: &Account, _role: &Role) -> laravel::Result<Access> {
        Self::require(account, Permission::RolesView).await
    }

    pub async fn create(account: &Account) -> laravel::Result<Access> {
        Self::require(account, Permission::RolesCreate).await
    }

    pub async fn update(account: &Account, _role: &Role) -> laravel::Result<Access> {
        Self::require(account, Permission::RolesUpdate).await
    }

    pub async fn delete(account: &Account, role: &Role) -> laravel::Result<Access> {
        let access = Self::require(account, Permission::RolesDelete).await?;

        Ok(if access.allowed() && role.is_default() {
            Access::deny("The default role belongs to every account and can't be deleted.")
        } else {
            access
        })
    }
}

impl RolePolicy {
    async fn require(account: &Account, permission: Permission) -> laravel::Result<Access> {
        permissions::require_any(account, &[permission], "You do not have permission to manage roles.").await
    }
}

#[factory(Role)]
pub struct RoleFactory;

impl RoleFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Role> {
        let slug = format!("role_{}", fake.unique().word().to_ascii_lowercase());

        create!(Role {
            name: slug.clone(),
            display_name: slug,
            weight: 0,
        })
    }
}
