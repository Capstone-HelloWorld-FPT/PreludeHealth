use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use super::visits::{RECEPTION, access};
use crate::models::{Account, PatientChoice, Visit};
use crate::services::bookings::{covering, visits};
use crate::services::care_access::Party;

#[laravel::input]
#[validate(authenticated)]
pub struct Covering {
    pub doctor_id: i64,
}

#[laravel::input]
#[validate(authenticated)]
pub struct DayChoice {
    pub choice: PatientChoice,
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Covering>,
) -> laravel::Result<Json<Value>> {
    let visit = Visit::find_or_fail(id).await?;
    let (actor, patient) = access(&account, &visit, &[RECEPTION, Party::DepartmentHead]).await?;
    let visit = Box::pin(covering::assign(&account, actor, &patient, id, input.doctor_id)).await?;

    Ok(Json(json!({ "visit": visits::view(visit).await? })))
}

/// The patient's answer, or what they told the reception on the phone.
pub async fn choose(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<DayChoice>,
) -> laravel::Result<Json<Value>> {
    let visit = Visit::find_or_fail(id).await?;
    let (actor, _) = access(&account, &visit, &[RECEPTION, Party::Decider]).await?;
    let visit = covering::choose(&account, actor, id, input.choice).await?;

    Ok(Json(json!({ "visit": visits::view(visit).await? })))
}
