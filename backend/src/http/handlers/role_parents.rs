use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::model::create;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::models::{Account, AuditAction, Role, RoleParent, RolePolicy, Subject};
use crate::services::permissions::{self, PermissionContext};

#[laravel::input]
#[validate(authorize(RolePolicy::update, route("role")))]
pub struct AttachRoleParent {
    #[validate(required, exists(Role::id))]
    pub parent_role_id: i64,
    #[serde(default)]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    role: Role,
    Valid(input): Valid<AttachRoleParent>,
) -> laravel::Result<Created<Value>> {
    if permissions::would_create_cycle(role.id, input.parent_role_id).await? {
        invalid!(parent_role_id => "Adding this parent role would create an inheritance cycle.");
    }

    let parent = db::transaction(async |_| {
        let parent = RoleParent::update_or_create(
            RoleParent::role_id.eq(role.id)
                & RoleParent::parent_role_id.eq(input.parent_role_id)
                & RoleParent::context.eq(&input.context),
            create!(RoleParent {
                expires_at: input.expires_at,
                ..
            }),
        )
        .await?;

        permissions::record_change(
            &account,
            Subject::from(&role),
            AuditAction::RoleParentAttached,
            json!({
                "parent_role_id": parent.parent_role_id,
                "context": parent.context,
                "expires_at": parent.expires_at,
            }),
        )
        .await?;

        Ok(parent)
    })
    .await?;

    Ok(Created(json!({ "parent": parent })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    role: Role,
    role_parent: RoleParent,
) -> laravel::Result<NoContent> {
    account.authorize(RolePolicy::update, &role).await?;

    if role_parent.role_id != role.id {
        return Err(laravel::abort(404));
    }

    let metadata = json!({ "parent_role_id": role_parent.parent_role_id, "context": role_parent.context });
    db::transaction(async |_| {
        role_parent.delete().await?;

        permissions::record_change(
            &account,
            Subject::from(&role),
            AuditAction::RoleParentDetached,
            metadata,
        )
        .await?;

        Ok(())
    })
    .await?;

    Ok(NoContent)
}
