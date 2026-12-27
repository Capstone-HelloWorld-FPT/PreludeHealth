use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde_json::{Value, json};

use crate::models::{Account, AuditAction, PermissionNode, Role, RolePolicy, Subject};
use crate::services::permissions::{self, KnownNode, NodePattern, NodeSetting, PermissionContext};

#[laravel::input]
#[validate(authorize(RolePolicy::update, route("role")))]
pub struct SetRolePermission {
    #[validate(required, max_length(128), KnownNode)]
    pub node: NodePattern,
    pub allowed: Option<bool>,
    #[serde(default)]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    role: Role,
    Valid(input): Valid<SetRolePermission>,
) -> laravel::Result<Created<Value>> {
    let subject = Subject::from(&role);
    let setting = NodeSetting {
        node: input.node,
        allowed: input.allowed.unwrap_or(true),
        context: input.context,
        expires_at: input.expires_at,
    };
    let node = db::transaction(async |_| {
        let node = permissions::set_node(subject, setting).await?;

        permissions::record_change(
            &account,
            subject,
            AuditAction::RolePermissionUpserted,
            json!({
                "node": node.node,
                "allowed": node.allowed,
                "context": node.context,
                "expires_at": node.expires_at,
            }),
        )
        .await?;

        Ok(node)
    })
    .await?;

    Ok(Created(json!({ "permission": node })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    role: Role,
    permission_node: PermissionNode,
) -> laravel::Result<NoContent> {
    account.authorize(RolePolicy::update, &role).await?;

    let subject = Subject::from(&role);
    if permission_node.subject() != subject {
        return Err(laravel::abort(404));
    }

    let node = permission_node.node.clone();
    db::transaction(async |_| {
        permission_node.delete().await?;

        permissions::record_change(
            &account,
            subject,
            AuditAction::RolePermissionDeleted,
            json!({ "node": node }),
        )
        .await?;

        Ok(())
    })
    .await?;

    Ok(NoContent)
}
