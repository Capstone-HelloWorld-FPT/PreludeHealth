use laravel::http::Created;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;
use serde_json::{Value, json};

use crate::models::{Account, CancelReason, Patient, Visit, VisitStatus};
use crate::services::bookings::visits::{self, NewVisit};
use crate::services::bookings::{Cancellation, NewTime, planned};
use crate::services::care_access::{self, Actor, Party};
use crate::services::permissions::Permission;
use crate::services::{cases, clinic_time, pages};

const MAIN_DOCTOR: Party = Party::MainDoctor(Permission::PatientsVisitsManage);
pub(super) const RECEPTION: Party = Party::Reception(Permission::AppointmentsManage);

#[laravel::query]
pub struct VisitQuery {
    pub from: Date,
    pub to: Date,
    pub doctor_id: Option<i64>,
    pub patient_id: Option<Uuid>,
    pub status: Option<VisitStatus>,
    pub limit: Option<u64>,
}

/// Every visit for the reception and the head; for a doctor, their own patients and the visits they cover. In the
/// order they were booked, without the old times of moved visits.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<VisitQuery>,
) -> laravel::Result<Json<Value>> {
    let (from, until) = (
        clinic_time::start_of(query.from)?,
        clinic_time::start_of(query.to.plus(1.days()))?,
    );
    let mut visits = Visit::query()
        .filter(
            (Visit::scheduled_at.ge(from) & Visit::scheduled_at.lt(until))
                | (Visit::scheduled_at.is_null()
                    & Visit::planned_week.ge(planned::monday_of(query.from))
                    & Visit::planned_week.le(query.to)),
        )
        .filter(Visit::cancel_reason.is_null() | Visit::cancel_reason.ne(CancelReason::Rescheduled));
    let sees_all = care_access::head(&account).await?.is_some()
        || care_access::holds(&account, Permission::AppointmentsManage).await?;
    if !sees_all {
        care_access::require_permission(&account, Permission::PatientsVisitsManage).await?;
        let episodes = cases::ids_as_doctor(account.id).await?;
        visits = visits.filter(
            Visit::episode_id.is_in(episodes)
                | (Visit::episode_id.is_null() & Visit::doctor_id.eq(account.id))
                | Visit::covering_doctor_id.eq(account.id),
        );
    }
    if let Some(doctor) = query.doctor_id {
        visits = visits.filter(Visit::doctor_id.eq(doctor) | Visit::covering_doctor_id.eq(doctor));
    }
    if let Some(patient) = query.patient_id {
        visits = visits.filter(Visit::patient_id.eq(patient));
    }
    if let Some(status) = query.status {
        visits = visits.filter(Visit::status.eq(status));
    }
    let page = visits
        .order_by(Visit::id.asc())
        .cursor_paginate(pages::size(query.limit))
        .await?;
    let (visits, next_cursor) = pages::split(page);

    Ok(Json(
        json!({ "visits": visits::views(visits).await?, "next_cursor": next_cursor }),
    ))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<NewVisit>,
) -> laravel::Result<Created<Value>> {
    let patient = Patient::find_or_fail(input.patient_id).await?;
    let actor = care_access::require(&account, &patient, &[MAIN_DOCTOR, RECEPTION], ("patient", patient.id)).await?;
    let visit = Box::pin(visits::book(&account, actor, &patient, input)).await?;

    Ok(Created(json!({ "visit": visits::view(visit).await? })))
}

pub async fn show(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let visit = Visit::find_or_fail(id).await?;
    // Nobody is the main doctor before the first visit, and a covering doctor has rights to the record only during the
    // visit. The booking itself holds no medical information...
    let is_theirs =
        visit.covering_doctor_id == Some(account.id) || (visit.episode_id.is_none() && visit.doctor_id == account.id);
    if !is_theirs || !care_access::holds(&account, Permission::PatientsVisitsManage).await? {
        access(&account, &visit, &[MAIN_DOCTOR, RECEPTION]).await?;
    }

    Ok(Json(json!({ "visit": visits::view(visit).await? })))
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<NewTime>,
) -> laravel::Result<Json<Value>> {
    let visit = Visit::find_or_fail(id).await?;
    let (actor, patient) = access(&account, &visit, &[MAIN_DOCTOR, RECEPTION, Party::Decider]).await?;
    let visit = Box::pin(visits::move_to(&account, actor, &patient, id, input)).await?;

    Ok(Json(json!({ "visit": visits::view(visit).await? })))
}

pub async fn cancel(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Cancellation>,
) -> laravel::Result<Json<Value>> {
    let visit = Visit::find_or_fail(id).await?;
    let (actor, patient) = access(&account, &visit, &[MAIN_DOCTOR, RECEPTION, Party::Decider]).await?;
    let visit = Box::pin(visits::cancel(&account, actor, &patient, id, input)).await?;

    Ok(Json(json!({ "visit": visits::view(visit).await? })))
}

pub async fn check_in(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let visit = Visit::find_or_fail(id).await?;
    let (actor, _) = access(&account, &visit, &[RECEPTION]).await?;
    let visit = visits::check_in(&account, actor, id).await?;

    Ok(Json(json!({ "visit": visits::view(visit).await? })))
}

pub(super) async fn access(account: &Account, visit: &Visit, allowed: &[Party]) -> laravel::Result<(Actor, Patient)> {
    let patient = Patient::find_or_fail(visit.patient_id).await?;
    let actor = care_access::require(account, &patient, allowed, ("visit", visit.id)).await?;

    Ok((actor, patient))
}
