use std::collections::{HashMap, HashSet};

use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{Account, AuditAction, AuditLogPolicy, PermissionAuditLog, Role, SubjectType};

/// The newest entries returned. The page filters and searches them in the browser.
const LIMIT: u64 = 1000;

#[derive(Serialize)]
struct AuditEntry {
    id: i64,
    action: AuditAction,
    actor: Option<Person>,
    target: Target,
    metadata: Value,
    created_at: Timestamp,
}

#[derive(Serialize)]
struct Person {
    id: i64,
    full_name: String,
    email: Option<String>,
}

#[derive(Serialize)]
struct Target {
    #[serde(rename = "type")]
    kind: SubjectType,
    id: i64,
    /// The target's current name, or the one recorded when it was deleted. `None` when it's gone.
    label: Option<String>,
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    account.authorize(AuditLogPolicy::view_any, ()).await?;

    let logs = PermissionAuditLog::query()
        .order_by(PermissionAuditLog::id.desc())
        .limit(LIMIT)
        .get()
        .await?;

    let mut account_ids: HashSet<i64> = logs.iter().filter_map(|log| log.actor_id).collect();
    account_ids.extend(
        logs.iter()
            .filter(|log| log.target_type == SubjectType::Account)
            .map(|log| log.target_id),
    );
    let accounts: HashMap<i64, Account> = Account::query()
        .filter(Account::id.is_in(account_ids))
        .get()
        .await?
        .into_iter()
        .map(|account| (account.id, account))
        .collect();
    let roles: HashMap<i64, String> = Role::query()
        .get()
        .await?
        .into_iter()
        .map(|role| (role.id, role.display_name))
        .collect();

    let entries: Vec<AuditEntry> = logs
        .into_iter()
        .map(|log| {
            let label = match log.target_type {
                SubjectType::Account => accounts.get(&log.target_id).map(Account::full_name),
                SubjectType::Role => roles
                    .get(&log.target_id)
                    .cloned()
                    .or_else(|| log.metadata.get("name").and_then(Value::as_str).map(str::to_owned)),
            };

            AuditEntry {
                id: log.id,
                action: log.action,
                actor: log.actor_id.and_then(|id| accounts.get(&id)).map(|actor| Person {
                    id: actor.id,
                    full_name: actor.full_name(),
                    email: actor.email.clone(),
                }),
                target: Target {
                    kind: log.target_type,
                    id: log.target_id,
                    label,
                },
                metadata: log.metadata,
                created_at: log.created_at,
            }
        })
        .collect();

    Ok(Json(json!({ "entries": entries, "limit": LIMIT })))
}
