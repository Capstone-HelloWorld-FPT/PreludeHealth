use laravel::http::{Created, NoContent};
use laravel::model::create;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::validation::{Field, InputValue, RuleError, ValidationRule};
use serde_json::{Value, json};

use crate::models::{AuditAction, PermissionPolicy, Role, Subject, User, UserRole};
use crate::services::permissions::{self, PermissionContext};

#[laravel::input]
#[validate(authorize(PermissionPolicy::manage_user_roles, route("user")))]
pub struct AssignUserRole {
    #[validate(required, exists(Role::id), NotDefaultRole)]
    pub role_id: i64,
    #[serde(default)]
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

/// Everyone holds the default role already, so assigning it would only add a misleading row.
struct NotDefaultRole;

impl ValidationRule for NotDefaultRole {
    async fn validate(&self, field: &Field<'_>) -> Result<(), RuleError> {
        let Some(id) = field.value.and_then(|value| match value {
            InputValue::Number(number) => number.as_i64(),
            _ => None,
        }) else {
            return Ok(());
        };
        let is_default = Role::query()
            .filter(Role::id.eq(id) & Role::name.eq(Role::DEFAULT))
            .exists()
            .await
            .map_err(RuleError::Failed)?;

        if is_default {
            Err(field.reject("Every account already holds the default role."))
        } else {
            Ok(())
        }
    }
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    target: User,
    Valid(input): Valid<AssignUserRole>,
) -> laravel::Result<Created<Value>> {
    let membership = UserRole::update_or_create(
        UserRole::user_id.eq(target.id) & UserRole::role_id.eq(input.role_id) & UserRole::context.eq(&input.context),
        create!(UserRole {
            expires_at: input.expires_at,
            ..
        }),
    )
    .await?;

    permissions::record_change(
        &user,
        Subject::from(&target),
        AuditAction::UserRoleAssigned,
        json!({
            "role_id": membership.role_id,
            "context": membership.context,
            "expires_at": membership.expires_at,
        }),
    )
    .await?;

    Ok(Created(json!({ "membership": membership })))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    target: User,
    user_role: UserRole,
) -> laravel::Result<NoContent> {
    user.authorize(PermissionPolicy::manage_user_roles, &target).await?;

    if user_role.user_id != target.id {
        return Err(laravel::abort(404));
    }

    let metadata = json!({ "role_id": user_role.role_id, "context": user_role.context });
    user_role.delete().await?;

    permissions::record_change(&user, Subject::from(&target), AuditAction::UserRoleRemoved, metadata).await?;

    Ok(NoContent)
}
