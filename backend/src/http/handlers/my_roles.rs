use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Account, Area, Role};
use crate::port::heads::Heads;
use crate::services::heads;
use crate::services::permissions::{self, GrantSource, PermissionContext};

/// What the signed-in account may do in the area of this session, so the app can choose its screens.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    current_head: Inject<dyn Heads>,
) -> laravel::Result<Json<Value>> {
    let mut held = Role::names_held_by(account.id).await?;
    if account.is_super_admin() && !held.iter().any(|name| name == Role::ADMIN) {
        held.push(Role::ADMIN.to_owned());
    }
    let decisions = permissions::decisions(&account, &PermissionContext::global(), permissions::session_area()).await?;
    let granted_directly = decisions
        .iter()
        .any(|decision| decision.allowed && decision.source == Some(GrantSource::DirectAccount));

    let mut areas = Vec::new();
    if granted_directly || held.iter().any(|name| !Role::is_personal(name)) {
        areas.push(Area::Work);
    }
    if areas.is_empty() || held.iter().any(|name| Role::is_personal(name)) {
        areas.push(Area::Personal);
    }
    let session = permissions::session_area();
    let area = if areas.contains(&session) { session } else { areas[0] };

    let roles: Vec<&String> = held
        .iter()
        .filter(|name| Role::BUILT_IN.contains(&name.as_str()))
        .filter(|name| Role::is_personal(name) == (area == Area::Personal))
        .collect();
    let at_work = area == Area::Work;
    let is_head = at_work
        && heads::flagged()
            .await?
            .is_some_and(|head| head.account_id == account.id);
    let is_acting_head = at_work
        && current_head
            .current()
            .await?
            .is_some_and(|head| head.account_id == account.id && head.acting_for_id.is_some());
    let allowed: Vec<_> = decisions
        .iter()
        .filter(|decision| decision.allowed)
        .map(|decision| decision.permission)
        .collect();

    Ok(Json(json!({
        "access": {
            "roles": roles,
            "is_department_head": is_head,
            "is_acting_head": is_acting_head,
            "permissions": allowed,
            "area": area,
            "areas": areas,
        },
    })))
}
