mod catalog;
mod context;
mod grants;
mod inheritance;
mod pattern;
mod resolver;

use laravel::auth::Access;
use laravel::db;
use laravel::model::create;
use laravel::time::Timestamp;
use serde_json::Value;

use crate::config::permissions::Permissions;
use crate::models::{
    Account, AccountRole, AccountStatus, AuditAction, PermissionAuditLog, PermissionNode, Subject, SubjectType,
};

use resolver::resolve;

pub use catalog::{Catalog, Module, Permission, PermissionDefinition, catalog};
pub use context::PermissionContext;
pub use inheritance::would_create_cycle;
pub use pattern::{Coverage, KnownNode, NodePattern};
pub use resolver::{Decision, GrantSource};

/// A permission node to set on an account or a role.
pub struct NodeSetting {
    pub node: NodePattern,
    pub allowed: bool,
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

pub async fn check(account: &Account, permission: Permission, context: &PermissionContext) -> laravel::Result<bool> {
    if account.is_super_admin() {
        return Ok(true);
    }
    let grants = grants::of_account(account.id).await?;

    Ok(resolve(&grants, permission, context, laravel::now().into()).allowed)
}

/// Allows the account when they hold any of the permissions globally.
pub async fn require_any(account: &Account, any_of: &[Permission], denial: &str) -> laravel::Result<Access> {
    let global = PermissionContext::global();
    for &permission in any_of {
        if check(account, permission, &global).await? {
            return Ok(Access::allow());
        }
    }

    Ok(Access::deny(denial))
}

/// The accounts that hold the permission globally, to notify them. Skips suspended ones.
pub async fn holders(permission: Permission) -> laravel::Result<Vec<Account>> {
    let with_role = AccountRole::query().select_column(AccountRole::account_id);
    let with_node = PermissionNode::query()
        .filter(PermissionNode::subject_type.eq(SubjectType::Account))
        .select_column(PermissionNode::subject_id);
    let config = laravel::config();
    let super_admins = &config.section::<Permissions>().super_admins;

    let candidates = Account::query()
        .filter(Account::id.is_in(with_role) | Account::id.is_in(with_node) | Account::email.is_in(super_admins))
        .filter(Account::status.eq(AccountStatus::Active))
        .get()
        .await?;

    let mut holders = Vec::new();
    for account in candidates {
        if check(&account, permission, &PermissionContext::global()).await? {
            holders.push(account);
        }
    }

    Ok(holders)
}

/// How every catalog permission resolves for the account, and why.
pub async fn decisions(account: &Account, context: &PermissionContext) -> laravel::Result<Vec<Decision>> {
    if account.is_super_admin() {
        return Ok(Permission::ALL
            .iter()
            .map(|&permission| Decision::super_admin(permission))
            .collect());
    }
    let grants = grants::of_account(account.id).await?;
    let now = laravel::now().into();

    Ok(Permission::ALL
        .iter()
        .map(|&permission| resolve(&grants, permission, context, now))
        .collect())
}

/// Nodes are keyed by subject, pattern, and context, so setting the same one again updates it.
pub async fn set_node(subject: Subject, setting: NodeSetting) -> laravel::Result<PermissionNode> {
    let NodeSetting {
        node,
        allowed,
        context,
        expires_at,
    } = setting;

    PermissionNode::update_or_create(
        PermissionNode::subject_type.eq(subject.kind())
            & PermissionNode::subject_id.eq(subject.id())
            & PermissionNode::node.eq(&node)
            & PermissionNode::context.eq(&context),
        create!(PermissionNode {
            allowed,
            expires_at,
            ..
        }),
    )
    .await
}

/// Writes the change to the audit log and, once it's committed, drops the cached grants it affects.
/// Call it in the transaction that makes the change, so neither is saved without the other.
pub async fn record_change(
    actor: &Account,
    subject: Subject,
    action: AuditAction,
    metadata: Value,
) -> laravel::Result<()> {
    create!(PermissionAuditLog {
        actor_id: Some(actor.id),
        action,
        target_type: subject.kind(),
        target_id: subject.id(),
        metadata,
    })
    .await?;

    db::after_commit(async move || match subject {
        Subject::Account(account_id) => grants::forget_account(account_id).await,
        // Any account may inherit the role, so every cached account goes stale...
        Subject::Role(_) => grants::forget_all().await,
    })
    .await
}
