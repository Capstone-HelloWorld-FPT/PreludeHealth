use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use super::visits::RECEPTION;
use crate::models::{Account, Patient, SlotWaitlistEntry};
use crate::services::bookings::waitlist::{self, NewEntry};
use crate::services::care_access::{self, Party};
use crate::services::permissions::Permission;

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    care_access::require_permission(&account, Permission::AppointmentsManage).await?;

    Ok(Json(
        json!({ "entries": waitlist::views(waitlist::open().await?).await? }),
    ))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<NewEntry>,
) -> laravel::Result<Created<Value>> {
    let patient = Patient::find_or_fail(input.patient_id).await?;
    let actor = care_access::require(
        &account,
        &patient,
        &[RECEPTION, Party::Decider],
        ("patient", patient.id),
    )
    .await?;
    let entry = waitlist::join(&account, actor, &patient, input).await?;

    Ok(Created(
        json!({ "entry": waitlist::views(vec![entry]).await?.pop().or_abort(404)? }),
    ))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<NoContent> {
    let entry = SlotWaitlistEntry::find_or_fail(id).await?;
    let patient = Patient::find_or_fail(entry.patient_id).await?;
    let actor = care_access::require(
        &account,
        &patient,
        &[RECEPTION, Party::Decider],
        ("slot_waitlist_entry", id),
    )
    .await?;
    waitlist::leave(&account, actor, entry).await?;

    Ok(NoContent)
}
