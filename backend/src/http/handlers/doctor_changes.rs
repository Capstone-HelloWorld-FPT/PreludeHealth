use laravel::http::Created;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;
use serde_json::{Value, json};

use super::roadmap_decisions::Decision;
use super::therapist_assignments::Handover;
use crate::models::{Account, AccountStatus, AssignmentRequest, RequestKind, RequestStatus};
use crate::services::care_access::{self, Party};
use crate::services::cases::{self, Case};
use crate::services::pages;
use crate::services::permissions::Permission;
use crate::services::refusal::Refusal;
use crate::services::staffing::doctor_changes::{self, NewDoctorChange};

const RECEPTION: Permission = Permission::AppointmentsStaffAssign;

#[laravel::query]
pub struct RequestQuery {
    pub status: Option<RequestStatus>,
    pub limit: Option<u64>,
}

/// Every request for the reception and the head; for a main doctor, those about their own patients.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<RequestQuery>,
) -> laravel::Result<Json<Value>> {
    let mut requests = AssignmentRequest::query().filter(AssignmentRequest::kind.ne(RequestKind::DoctorWaitlist));
    let sees_all = care_access::head(&account).await?.is_some() || care_access::holds(&account, RECEPTION).await?;
    if !sees_all {
        care_access::require_permission(&account, Permission::PatientsRoadmapsView).await?;
        let episodes = cases::ids_as_doctor(account.id).await?;
        requests = requests.filter(AssignmentRequest::episode_id.is_in(episodes));
    }
    if let Some(status) = query.status {
        requests = requests.filter(AssignmentRequest::status.eq(status));
    }
    let page = requests
        .order_by(AssignmentRequest::created_at.desc())
        .order_by(AssignmentRequest::id.desc())
        .cursor_paginate(pages::size(query.limit))
        .await?;
    let (requests, next_cursor) = pages::split(page);

    Ok(Json(
        json!({ "requests": doctor_changes::views(requests).await?, "next_cursor": next_cursor }),
    ))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Params(episode_id): Params<Uuid>,
    Valid(input): Valid<NewDoctorChange>,
) -> laravel::Result<Created<Value>> {
    let mut case = Case::load(episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::Reception(RECEPTION)],
            ("treatment_episode", episode_id),
        )
        .await?;
    let request = Box::pin(doctor_changes::request(&account, actor, &mut case, input)).await?;

    Ok(Created(json!({ "request": doctor_changes::view(request).await? })))
}

pub async fn show(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let (request, case) = load(id).await?;
    let mut readers = vec![
        Party::MainDoctor(Permission::PatientsRoadmapsView),
        Party::DepartmentHead,
    ];
    // The second approver sees only the requests that are theirs to decide...
    readers.extend(doctor_changes::decider(&request, &case).await?.map(|it| it.party));
    let actor = case.require(&account, &readers, ("assignment_request", id)).await?;
    if !matches!(actor.party, Party::MainDoctor(_)) {
        case.log_head_view(&account, actor).await?;
    }

    Ok(Json(json!({
        "handover_note": request.handover_note.clone(),
        "request": doctor_changes::view(request).await?,
    })))
}

pub async fn update_handover(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Handover>,
) -> laravel::Result<Json<Value>> {
    let (request, mut case) = load(id).await?;
    let old_doctor = Account::find(request.from_account_id.or_abort(404)?).await?;
    // The head writes it only when the old doctor has left...
    let writer = if old_doctor.is_some_and(|it| it.status == AccountStatus::Active) {
        Party::MainDoctor(Permission::PatientsHandoversWrite)
    } else {
        Party::DepartmentHead
    };
    let actor = case.require(&account, &[writer], ("assignment_request", id)).await?;
    let request = doctor_changes::write_handover(&account, actor, &mut case, id, input.handover_note).await?;

    Ok(Json(json!({ "request": doctor_changes::view(request).await? })))
}

pub async fn decide(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Decision>,
) -> laravel::Result<Json<Value>> {
    let (request, mut case) = load(id).await?;
    let decider = doctor_changes::decider(&request, &case)
        .await?
        .ok_or_else(|| Refusal::new("head_unavailable", "The clinic has no head now."))?;
    let actor = case
        .require(&account, &[decider.party], ("assignment_request", id))
        .await?;
    let reason = input.reason.filter(|it| !it.trim().is_empty());
    if reason.is_none() && (!input.approved || decider.is_self_approval) {
        invalid!(reason => "Say why.");
    }

    let mut request = match reason {
        Some(reason) if !input.approved => doctor_changes::reject(&account, actor, &mut case, id, reason).await?,
        reason => Box::pin(doctor_changes::approve(&account, actor, &mut case, id, reason)).await?,
    };
    request.refresh().await?;

    Ok(Json(json!({ "request": doctor_changes::view(request).await? })))
}

async fn load(id: Uuid) -> laravel::Result<(AssignmentRequest, Case)> {
    let request = AssignmentRequest::find_or_fail(id).await?;
    let case = Case::load(request.episode_id.or_abort(404)?).await?;

    Ok((request, case))
}
