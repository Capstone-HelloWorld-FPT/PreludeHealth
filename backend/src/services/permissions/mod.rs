mod catalog;
mod context;
mod grants;
mod inheritance;
mod pattern;
mod resolver;

use laravel::auth::Access;
use laravel::model::create;
use laravel::time::Timestamp;
use serde_json::Value;

use crate::models::{AuditAction, PermissionAuditLog, PermissionNode, Subject, User};

use resolver::resolve;

pub use catalog::{Catalog, Module, Permission, PermissionDefinition, catalog};
pub use context::PermissionContext;
pub use inheritance::would_create_cycle;
pub use pattern::{Coverage, KnownNode, NodePattern};
pub use resolver::{Decision, GrantSource};

/// A permission node to set on a user or a role.
pub struct NodeSetting {
    pub node: NodePattern,
    pub allowed: bool,
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

pub async fn check(user: &User, permission: Permission, context: &PermissionContext) -> laravel::Result<bool> {
    if user.is_super_admin() {
        return Ok(true);
    }
    let grants = grants::of_user(user.id).await?;

    Ok(resolve(&grants, permission, context, laravel::now().into()).allowed)
}

/// Allows the user when they hold any of the permissions globally.
pub async fn require_any(user: &User, any_of: &[Permission], denial: &str) -> laravel::Result<Access> {
    let global = PermissionContext::global();
    for &permission in any_of {
        if check(user, permission, &global).await? {
            return Ok(Access::allow());
        }
    }

    Ok(Access::deny(denial))
}

/// How every catalog permission resolves for the user, and why.
pub async fn decisions(user: &User, context: &PermissionContext) -> laravel::Result<Vec<Decision>> {
    if user.is_super_admin() {
        return Ok(Permission::ALL
            .iter()
            .map(|&permission| Decision::super_admin(permission))
            .collect());
    }
    let grants = grants::of_user(user.id).await?;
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

/// Drops the cached grants the change affects and writes it to the audit log.
pub async fn record_change(
    actor: &User,
    subject: Subject,
    action: AuditAction,
    metadata: Value,
) -> laravel::Result<()> {
    match subject {
        Subject::User(user_id) => grants::forget_user(user_id).await?,
        // Any user may inherit the role, so every cached user goes stale...
        Subject::Role(_) => grants::forget_all().await?,
    }

    create!(PermissionAuditLog {
        actor_id: Some(actor.id),
        action,
        target_type: subject.kind(),
        target_id: subject.id(),
        metadata,
    })
    .await?;

    Ok(())
}
