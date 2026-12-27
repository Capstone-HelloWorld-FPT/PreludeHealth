use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::model::create;
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::validation::{Field, InputValue, RuleError, ValidationRule};
use serde_json::{Value, json};

use crate::models::{Account, AccountRole, AuditAction, PermissionPolicy, Role, Subject};
use crate::services::permissions::{self, PermissionContext};

#[laravel::input]
#[validate(authorize(PermissionPolicy::manage_account_roles, route("account")))]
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
    Authenticated(account): Authenticated<Account>,
    target: Account,
    Valid(input): Valid<AssignUserRole>,
) -> laravel::Result<Created<Value>> {
    let membership = db::transaction(async |_| {
        let membership = AccountRole::update_or_create(
            AccountRole::account_id.eq(target.id)
                & AccountRole::role_id.eq(input.role_id)
                & AccountRole::context.eq(&input.context),
            create!(AccountRole {
                expires_at: input.expires_at,
                ..
            }),
        )
        .await?;

        permissions::record_change(
            &account,
            Subject::from(&target),
            AuditAction::AccountRoleAssigned,
            json!({
                "role_id": membership.role_id,
                "context": membership.context,
                "expires_at": membership.expires_at,
            }),
        )
        .await?;

        Ok(membership)
    })
    .await?;

    Ok(Created(json!({ "membership": membership })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    target: Account,
    account_role: AccountRole,
) -> laravel::Result<NoContent> {
    account
        .authorize(PermissionPolicy::manage_account_roles, &target)
        .await?;

    if account_role.account_id != target.id {
        return Err(laravel::abort(404));
    }

    let metadata = json!({ "role_id": account_role.role_id, "context": account_role.context });
    db::transaction(async |_| {
        account_role.delete().await?;

        permissions::record_change(
            &account,
            Subject::from(&target),
            AuditAction::AccountRoleRemoved,
            metadata,
        )
        .await?;

        Ok(())
    })
    .await?;

    Ok(NoContent)
}
