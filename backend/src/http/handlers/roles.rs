use std::collections::HashMap;

use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::Sometimes;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{Account, AuditAction, PermissionNode, Role, RoleParent, RolePolicy, Subject, SubjectType};
use crate::services::permissions;

#[derive(Serialize)]
struct RoleDetails {
    #[serde(flatten)]
    role: Role,
    is_default: bool,
    parents: Vec<RoleParent>,
    permissions: Vec<PermissionNode>,
}

#[laravel::input(fills = Role)]
#[validate(authorize(RolePolicy::create))]
pub struct StoreRole {
    #[transform(lowercase)]
    #[validate(
        required,
        max_length(64),
        regex(r"\A[a-z0-9_-]+\z")
            .message("Role name may only contain lowercase letters, numbers, underscores, and hyphens."),
        unique(Role::name)
    )]
    pub name: String,
    #[validate(required, max_length(120))]
    pub display_name: String,
    #[validate(max_length(255))]
    pub description: Option<String>,
    #[serde(default)]
    pub weight: i32,
}

#[laravel::input(fills = Role)]
#[validate(authorize(RolePolicy::update, route("role")))]
pub struct UpdateRole {
    #[validate(max_length(120))]
    pub display_name: Sometimes<String>,
    #[validate(max_length(255))]
    pub description: Sometimes<Option<String>>,
    pub weight: Sometimes<i32>,
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    account.authorize(RolePolicy::view_any, ()).await?;

    let roles = Role::query()
        .order_by(Role::weight.desc())
        .order_by(Role::id.asc())
        .get()
        .await?;

    let mut parents_by_role: HashMap<i64, Vec<RoleParent>> = HashMap::new();
    for link in RoleParent::query().order_by(RoleParent::id.asc()).get().await? {
        parents_by_role.entry(link.role_id).or_default().push(link);
    }

    let mut nodes_by_role: HashMap<i64, Vec<PermissionNode>> = HashMap::new();
    for node in PermissionNode::query()
        .filter(PermissionNode::subject_type.eq(SubjectType::Role))
        .order_by(PermissionNode::id.asc())
        .get()
        .await?
    {
        nodes_by_role.entry(node.subject_id).or_default().push(node);
    }

    let roles: Vec<RoleDetails> = roles
        .into_iter()
        .map(|role| RoleDetails {
            is_default: role.is_default(),
            parents: parents_by_role.remove(&role.id).unwrap_or_default(),
            permissions: nodes_by_role.remove(&role.id).unwrap_or_default(),
            role,
        })
        .collect();

    Ok(Json(json!({ "roles": roles })))
}

pub async fn show(Authenticated(account): Authenticated<Account>, role: Role) -> laravel::Result<Json<Value>> {
    account.authorize(RolePolicy::view, &role).await?;

    let parents = RoleParent::query()
        .filter(RoleParent::role_id.eq(role.id))
        .order_by(RoleParent::id.asc())
        .get()
        .await?;
    let permissions = PermissionNode::of(Subject::from(&role)).await?;

    Ok(Json(json!({
        "role": RoleDetails {
            is_default: role.is_default(),
            role,
            parents,
            permissions,
        },
    })))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<StoreRole>,
) -> laravel::Result<Created<Value>> {
    let role = db::transaction(async |_| {
        let role = create!(Role { ..input }).await?;

        permissions::record_change(
            &account,
            Subject::from(&role),
            AuditAction::RoleCreated,
            json!({ "name": role.name, "weight": role.weight }),
        )
        .await?;

        Ok(role)
    })
    .await?;

    Ok(Created(json!({ "role": role })))
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    mut role: Role,
    Valid(input): Valid<UpdateRole>,
) -> laravel::Result<Json<Value>> {
    db::transaction(async |_| {
        update!(role { ..input }).await?;

        permissions::record_change(
            &account,
            Subject::from(&role),
            AuditAction::RoleUpdated,
            json!({ "display_name": role.display_name, "weight": role.weight }),
        )
        .await?;

        Ok(())
    })
    .await?;

    Ok(Json(json!({ "role": role })))
}

pub async fn destroy(Authenticated(account): Authenticated<Account>, role: Role) -> laravel::Result<NoContent> {
    account.authorize(RolePolicy::delete, &role).await?;

    let subject = Subject::from(&role);
    let name = role.name.clone();

    db::transaction(async |_| {
        // Permission nodes point at their subject without a foreign key, so they don't cascade...
        PermissionNode::query()
            .filter(PermissionNode::subject_type.eq(subject.kind()) & PermissionNode::subject_id.eq(subject.id()))
            .delete()
            .await?;
        role.delete().await?;

        permissions::record_change(&account, subject, AuditAction::RoleDeleted, json!({ "name": name })).await?;

        Ok(())
    })
    .await?;

    Ok(NoContent)
}
