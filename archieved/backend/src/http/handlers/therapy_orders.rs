use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, OrderStatus, TherapyOrder};
use crate::services::care_access::{self, Party};
use crate::services::cases::{self, Case};
use crate::services::pages;
use crate::services::permissions::Permission;
use crate::services::staffing::orders::{self, NewOrder};

#[laravel::query]
pub struct OrderQuery {
    pub status: Option<OrderStatus>,
    pub episode_id: Option<Uuid>,
    pub limit: Option<u64>,
}

/// Every order for the reception; for a doctor or therapist, those of the patients they treat now.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<OrderQuery>,
) -> laravel::Result<Json<Value>> {
    let mut orders = TherapyOrder::query();
    if !care_access::holds(&account, Permission::AppointmentsStaffAssign).await? {
        care_access::require_permission(&account, Permission::PatientsRoadmapsView).await?;
        let mut episodes = cases::ids_as_doctor(account.id).await?;
        episodes.extend(cases::ids_as_therapist(account.id).await?);
        orders = orders.filter(TherapyOrder::episode_id.is_in(episodes));
    }
    if let Some(status) = query.status {
        orders = orders.filter(TherapyOrder::status.eq(status));
    }
    if let Some(episode) = query.episode_id {
        orders = orders.filter(TherapyOrder::episode_id.eq(episode));
    }
    let page = orders
        .order_by(TherapyOrder::created_at.desc())
        .order_by(TherapyOrder::id.desc())
        .cursor_paginate(pages::size(query.limit))
        .await?;
    let (orders, next_cursor) = pages::split(page);

    Ok(Json(
        json!({ "orders": orders::views(orders).await?, "next_cursor": next_cursor }),
    ))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Params(episode_id): Params<Uuid>,
    Valid(input): Valid<NewOrder>,
) -> laravel::Result<Created<Value>> {
    let mut case = Case::load(episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::MainDoctor(Permission::PatientsTherapyOrdersManage)],
            ("treatment_episode", episode_id),
        )
        .await?;
    let order = Box::pin(orders::create(&account, actor, &mut case, input)).await?;

    Ok(Created(json!({ "order": orders::view(order).await? })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<NoContent> {
    let order = TherapyOrder::find_or_fail(id).await?;
    let mut case = Case::load(order.episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::MainDoctor(Permission::PatientsTherapyOrdersManage)],
            ("therapy_order", id),
        )
        .await?;
    orders::cancel(&account, actor, &mut case, id).await?;

    Ok(NoContent)
}
