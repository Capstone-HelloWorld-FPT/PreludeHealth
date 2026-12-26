use std::collections::HashMap;

use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{Account, AccountPolicy, AccountRole, AccountStatus, Role};

#[derive(Serialize)]
struct AccountRoleSummary {
    id: i64,
    name: String,
    display_name: String,
    weight: i32,
}

#[derive(Serialize)]
struct AccountListItem {
    id: i64,
    full_name: String,
    email: Option<String>,
    phone: Option<String>,
    status: AccountStatus,
    email_verified: bool,
    created_at: Timestamp,
    is_super_admin: bool,
    roles: Vec<AccountRoleSummary>,
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    account.authorize(AccountPolicy::view_any, ()).await?;

    let accounts = Account::query().order_by(Account::id.asc()).get().await?;
    let roles_by_id: HashMap<i64, Role> = Role::query()
        .get()
        .await?
        .into_iter()
        .map(|role| (role.id, role))
        .collect();

    let mut role_ids_by_account: HashMap<i64, Vec<i64>> = HashMap::new();
    for membership in AccountRole::query().order_by(AccountRole::id.asc()).get().await? {
        role_ids_by_account
            .entry(membership.account_id)
            .or_default()
            .push(membership.role_id);
    }

    let items: Vec<AccountListItem> = accounts
        .into_iter()
        .map(|account| {
            let mut roles: Vec<AccountRoleSummary> = role_ids_by_account
                .remove(&account.id)
                .unwrap_or_default()
                .into_iter()
                .filter_map(|role_id| roles_by_id.get(&role_id))
                .map(|role| AccountRoleSummary {
                    id: role.id,
                    name: role.name.clone(),
                    display_name: role.display_name.clone(),
                    weight: role.weight,
                })
                .collect();

            roles.sort_by(|a, b| b.weight.cmp(&a.weight).then_with(|| a.id.cmp(&b.id)));

            AccountListItem {
                id: account.id,
                full_name: account.full_name(),
                is_super_admin: account.is_super_admin(),
                email: account.email,
                phone: account.phone,
                status: account.status,
                email_verified: account.email_verified_at.is_some(),
                created_at: account.created_at,
                roles,
            }
        })
        .collect();

    Ok(Json(json!({ "accounts": items })))
}
