use std::collections::HashMap;

use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{Role, User, UserPolicy, UserRole};

#[derive(Serialize)]
struct UserRoleSummary {
    id: i64,
    name: String,
    display_name: String,
    weight: i32,
}

#[derive(Serialize)]
struct UserListItem {
    id: i64,
    full_name: String,
    email: String,
    email_verified: bool,
    created_at: Timestamp,
    is_super_admin: bool,
    roles: Vec<UserRoleSummary>,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Json<Value>> {
    user.authorize(UserPolicy::view_any, ()).await?;

    let users = User::query().order_by(User::id.asc()).get().await?;
    let roles_by_id: HashMap<i64, Role> = Role::query()
        .get()
        .await?
        .into_iter()
        .map(|role| (role.id, role))
        .collect();

    let mut role_ids_by_user: HashMap<i64, Vec<i64>> = HashMap::new();
    for membership in UserRole::query().order_by(UserRole::id.asc()).get().await? {
        role_ids_by_user
            .entry(membership.user_id)
            .or_default()
            .push(membership.role_id);
    }

    let items: Vec<UserListItem> = users
        .into_iter()
        .map(|account| {
            let mut roles: Vec<UserRoleSummary> = role_ids_by_user
                .remove(&account.id)
                .unwrap_or_default()
                .into_iter()
                .filter_map(|role_id| roles_by_id.get(&role_id))
                .map(|role| UserRoleSummary {
                    id: role.id,
                    name: role.name.clone(),
                    display_name: role.display_name.clone(),
                    weight: role.weight,
                })
                .collect();

            roles.sort_by(|a, b| b.weight.cmp(&a.weight).then_with(|| a.id.cmp(&b.id)));

            UserListItem {
                id: account.id,
                full_name: account.full_name(),
                is_super_admin: account.is_super_admin(),
                email: account.email,
                email_verified: account.email_verified_at.is_some(),
                created_at: account.created_at,
                roles,
            }
        })
        .collect();

    Ok(Json(json!({ "users": items })))
}
