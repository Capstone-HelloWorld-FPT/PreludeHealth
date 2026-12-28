//! Who takes a therapy order: choosing the therapist, their handover, and changing them.

use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, TherapyOrder};
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::staffing::therapists::{self, TherapistChange};
use crate::services::staffing::{candidates, orders};

#[laravel::input]
#[validate(authenticated)]
pub struct Choice {
    pub therapist_id: i64,
}

#[laravel::input]
#[validate(authenticated)]
pub struct Handover {
    #[validate(required)]
    pub handover_note: String,
}

pub async fn candidates(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let order = TherapyOrder::find_or_fail(id).await?;
    let case = Case::load(order.episode_id).await?;
    case.require(&account, &[therapists::assigner().await?], ("therapy_order", id))
        .await?;

    Ok(Json(
        json!({ "candidates": candidates::for_order(&order, &case.patient).await? }),
    ))
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Choice>,
) -> laravel::Result<Json<Value>> {
    let order = TherapyOrder::find_or_fail(id).await?;
    let mut case = Case::load(order.episode_id).await?;
    let actor = case
        .require(&account, &[therapists::assigner().await?], ("therapy_order", id))
        .await?;
    let order = Box::pin(therapists::assign(&account, actor, &mut case, id, input.therapist_id)).await?;

    Ok(Json(json!({ "order": orders::view(order).await? })))
}

pub async fn change(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<TherapistChange>,
) -> laravel::Result<Created<Value>> {
    let order = TherapyOrder::find_or_fail(id).await?;
    let mut case = Case::load(order.episode_id).await?;
    let actor = case
        .require(&account, &[therapists::assigner().await?], ("therapy_order", id))
        .await?;
    let order = Box::pin(therapists::change(&account, actor, &mut case, id, input)).await?;

    Ok(Created(json!({ "order": orders::view(order).await? })))
}

pub async fn show_handover(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let order = TherapyOrder::find_or_fail(id).await?;
    let case = Case::load(order.episode_id).await?;
    let readers = [Party::MainDoctor, Party::Therapist].map(|party| party(Permission::PatientsRoadmapsView));
    case.require(&account, &readers, ("therapy_order", id)).await?;

    Ok(Json(json!({ "handover_note": therapists::handover(&order).await? })))
}

pub async fn update_handover(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Handover>,
) -> laravel::Result<NoContent> {
    let order = TherapyOrder::find_or_fail(id).await?;
    let mut case = Case::load(order.episode_id).await?;
    let writers = [Party::MainDoctor, Party::Therapist].map(|party| party(Permission::PatientsHandoversWrite));
    let actor = case.require(&account, &writers, ("therapy_order", id)).await?;
    therapists::write_handover(&account, actor, &mut case, id, input.handover_note).await?;

    Ok(NoContent)
}
