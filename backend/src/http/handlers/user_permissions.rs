use std::collections::HashMap;

use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{AuditAction, PermissionNode, PermissionPolicy, Role, Subject, User, UserRole};
use crate::services::permissions::{self, KnownNode, NodePattern, NodeSetting, PermissionContext};

#[derive(Serialize)]
struct AssignedRole {
    id: i64,
    role_id: i64,
    name: String,
    display_name: String,
    weight: i32,
    context: PermissionContext,
    expires_at: Option<Timestamp>,
}

#[laravel::input]
#[validate(authorize(PermissionPolicy::manage_user_permissions, route("user")))]
pub struct SetUserPermission {
    #[validate(required, max_length(128), KnownNode)]
    pub node: NodePattern,
    pub allowed: Option<bool>,
    #[serde(default)]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

pub async fn index(Authenticated(user): Authenticated<User>, target: User) -> laravel::Result<Json<Value>> {
    user.authorize(PermissionPolicy::view_user_permissions, &target).await?;

    let roles = assigned_roles(&target).await?;
    let direct_permissions = PermissionNode::of(Subject::from(&target)).await?;
    let effective_permissions = permissions::decisions(&target, &PermissionContext::global()).await?;

    Ok(Json(json!({
        "user": {
            "id": target.id,
            "full_name": target.full_name(),
            "email": target.email,
            "is_super_admin": target.is_super_admin(),
        },
        "roles": roles,
        "direct_permissions": direct_permissions,
        "effective_permissions": effective_permissions,
    })))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    target: User,
    Valid(input): Valid<SetUserPermission>,
) -> laravel::Result<Created<Value>> {
    let subject = Subject::from(&target);
    let setting = NodeSetting {
        node: input.node,
        allowed: input.allowed.unwrap_or(true),
        context: input.context,
        expires_at: input.expires_at,
    };
    let node = permissions::set_node(subject, setting).await?;

    permissions::record_change(
        &user,
        subject,
        AuditAction::UserPermissionUpserted,
        json!({
            "node": node.node,
            "allowed": node.allowed,
            "context": node.context,
            "expires_at": node.expires_at,
        }),
    )
    .await?;

    Ok(Created(json!({ "permission": node })))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    target: User,
    permission_node: PermissionNode,
) -> laravel::Result<NoContent> {
    user.authorize(PermissionPolicy::manage_user_permissions, &target)
        .await?;

    let subject = Subject::from(&target);
    if permission_node.subject() != subject {
        return Err(laravel::abort(404));
    }

    let node = permission_node.node.clone();
    permission_node.delete().await?;

    permissions::record_change(
        &user,
        subject,
        AuditAction::UserPermissionDeleted,
        json!({ "node": node }),
    )
    .await?;

    Ok(NoContent)
}

async fn assigned_roles(target: &User) -> laravel::Result<Vec<AssignedRole>> {
    let memberships = UserRole::query()
        .filter(UserRole::user_id.eq(target.id))
        .order_by(UserRole::id.asc())
        .get()
        .await?;

    let role_ids: Vec<i64> = memberships.iter().map(|membership| membership.role_id).collect();
    let roles: HashMap<i64, Role> = Role::query()
        .filter(Role::id.is_in(role_ids))
        .get()
        .await?
        .into_iter()
        .map(|role| (role.id, role))
        .collect();

    Ok(memberships
        .into_iter()
        .filter_map(|membership| {
            let role = roles.get(&membership.role_id)?;
            Some(AssignedRole {
                id: membership.id,
                role_id: role.id,
                name: role.name.clone(),
                display_name: role.display_name.clone(),
                weight: role.weight,
                context: membership.context,
                expires_at: membership.expires_at,
            })
        })
        .collect())
}
