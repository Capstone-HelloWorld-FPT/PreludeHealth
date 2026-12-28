use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use super::visits::RECEPTION;
use crate::models::{Account, CallTask, Patient};
use crate::services::permissions::Permission;
use crate::services::{call_tasks, care_access, pages};

#[laravel::query]
pub struct CallTaskQuery {
    pub limit: Option<u64>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct CallResult {
    #[validate(required)]
    pub result: String,
}

/// The calls still to make, oldest first.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<CallTaskQuery>,
) -> laravel::Result<Json<Value>> {
    care_access::require_permission(&account, Permission::AppointmentsManage).await?;
    let page = CallTask::query()
        .filter(CallTask::done_at.is_null())
        .order_by(CallTask::created_at.asc())
        .order_by(CallTask::id.asc())
        .cursor_paginate(pages::size(query.limit))
        .await?;
    let (tasks, next_cursor) = pages::split(page);

    Ok(Json(
        json!({ "call_tasks": call_tasks::views(tasks).await?, "next_cursor": next_cursor }),
    ))
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<CallResult>,
) -> laravel::Result<Json<Value>> {
    let task = CallTask::find_or_fail(id).await?;
    let patient = Patient::find_or_fail(task.patient_id).await?;
    let actor = care_access::require(&account, &patient, &[RECEPTION], ("call_task", id)).await?;
    let mut task = call_tasks::complete(&account, actor, task, input.result).await?;
    task.refresh().await?;

    Ok(Json(
        json!({ "call_task": call_tasks::views(vec![task]).await?.pop().or_abort(404)? }),
    ))
}
