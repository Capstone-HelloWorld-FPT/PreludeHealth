use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use super::visits::RECEPTION;
use crate::models::{Account, TherapySession};
use crate::services::bookings::{Cancellation, NewTime, sessions};
use crate::services::care_access::{Actor, Party};
use crate::services::cases::Case;

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<NewTime>,
) -> laravel::Result<Json<Value>> {
    let (actor, case) = access(&account, id).await?;
    let session = Box::pin(sessions::move_to(&account, actor, &case, id, input)).await?;

    Ok(Json(json!({ "session": sessions::view(session).await? })))
}

pub async fn cancel(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Cancellation>,
) -> laravel::Result<Json<Value>> {
    let (actor, case) = access(&account, id).await?;
    let session = Box::pin(sessions::cancel(&account, actor, &case, id, input)).await?;

    Ok(Json(json!({ "session": sessions::view(session).await? })))
}

async fn access(account: &Account, id: Uuid) -> laravel::Result<(Actor, Case)> {
    let session = TherapySession::find_or_fail(id).await?;
    let case = Case::load(session.episode_id).await?;
    let actor = case
        .require(account, &[RECEPTION, Party::Decider], ("therapy_session", id))
        .await?;

    Ok((actor, case))
}
