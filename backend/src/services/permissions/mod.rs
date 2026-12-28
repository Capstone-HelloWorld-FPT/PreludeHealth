mod catalog;
mod context;
mod grants;
mod inheritance;
mod pattern;
mod resolver;

use laravel::auth::Access;
use laravel::context as request_context;
use laravel::db;
use laravel::model::create;
use laravel::time::Timestamp;
use serde_json::Value;

use crate::models::{Account, Area, AuditAction, PermissionAuditLog, PermissionNode, Subject};

use resolver::{Grant, resolve};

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

const AREA: &str = "session_area";

/// Remembers which area the request's session is in, for the checks that follow.
pub fn enter_area(area: Area) {
    request_context::add_hidden(AREA, area);
}

/// The area of the request's session. Jobs and commands have no session and count as work.
pub fn session_area() -> Area {
    request_context::get_hidden(AREA).unwrap_or_default()
}

/// Whether the signed-in account holds the permission in the area of its session.
pub async fn check(account: &Account, permission: Permission, context: &PermissionContext) -> laravel::Result<bool> {
    let area = session_area();
    if rules_everything(account, area) && !permission.is_about_patients() {
        return Ok(true);
    }
    let grants = grants_in(account, area).await?;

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

/// How every catalog permission resolves for the account in that area, and why.
pub async fn decisions(account: &Account, context: &PermissionContext, area: Area) -> laravel::Result<Vec<Decision>> {
    let rules_everything = rules_everything(account, area);
    let grants = grants_in(account, area).await?;
    let now = laravel::now().into();

    Ok(Permission::ALL
        .iter()
        .map(|&permission| {
            if rules_everything && !permission.is_about_patients() {
                Decision::super_admin(permission)
            } else {
                resolve(&grants, permission, context, now)
            }
        })
        .collect())
}

/// Super admins rule everything but patients' data, which only their other grants can open.
fn rules_everything(account: &Account, area: Area) -> bool {
    area == Area::Work && account.is_super_admin()
}

async fn grants_in(account: &Account, area: Area) -> laravel::Result<Vec<Grant>> {
    let mut grants = grants::of_account(account.id).await?;
    grants.retain(|grant| grant.counts_in(area));

    Ok(grants)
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
