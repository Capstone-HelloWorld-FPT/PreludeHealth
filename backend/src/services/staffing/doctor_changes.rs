//! Changing the main doctor: the reception asks, the head decides, and there is exactly one main doctor all along.

use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use crate::models::{
    Account, AccountStatus, AssignRole, Assignment, AssignmentRequest, CallTaskKind, Doctor, Proposal, ProposalStatus,
    RequestKind, RequestStatus, TreatmentEpisode, VisitStatus,
};
use crate::port::caregivers::CaregiverGroup;
use crate::port::heads::Heads;
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::{Actor, Party};
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::people::{AccountRef, PatientRef, People};
use crate::services::refusal::Refusal;
use crate::services::{bookings, client_requests};

#[laravel::input]
#[validate(authenticated)]
pub struct NewDoctorChange {
    pub client_key: Uuid,
    pub doctor_id: i64,
    #[validate(required)]
    pub reason: String,
}

#[derive(Serialize)]
pub struct RequestView {
    id: Uuid,
    patient: PatientRef,
    episode_id: Option<Uuid>,
    kind: RequestKind,
    from: Option<AccountRef>,
    to: Option<AccountRef>,
    reason: String,
    status: RequestStatus,
    requested_by: AccountRef,
    created_at: Timestamp,
    has_handover: bool,
    decided_by: Option<AccountRef>,
    decision_reason: Option<String>,
}

pub async fn view(request: AssignmentRequest) -> laravel::Result<RequestView> {
    views(vec![request]).await?.pop().or_abort(404)
}

pub async fn views(requests: Vec<AssignmentRequest>) -> laravel::Result<Vec<RequestView>> {
    let accounts = requests.iter().flat_map(|it| {
        [
            Some(it.requested_by),
            it.from_account_id,
            it.to_account_id,
            it.decided_by,
        ]
        .into_iter()
        .flatten()
    });
    let people = People::load(accounts, requests.iter().map(|it| it.patient_id)).await?;

    requests
        .into_iter()
        .map(|it| {
            Ok(RequestView {
                patient: people.patient(it.patient_id)?,
                from: people.optional_account(it.from_account_id)?,
                to: people.optional_account(it.to_account_id)?,
                requested_by: people.account(it.requested_by)?,
                decided_by: people.optional_account(it.decided_by)?,
                has_handover: it.handover_note.is_some(),
                id: it.id,
                episode_id: it.episode_id,
                kind: it.kind,
                reason: it.reason,
                status: it.status,
                created_at: it.created_at,
                decision_reason: it.decision_reason,
            })
        })
        .collect()
}

pub async fn request(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    input: NewDoctorChange,
) -> laravel::Result<AssignmentRequest> {
    let id = Box::pin(client_requests::once(
        account,
        input.client_key,
        "doctor_change.request",
        async || {
            case.lock().await?;
            case.require_active()?;
            let current = case
                .main_doctor_id()
                .await?
                .ok_or_else(|| Refusal::new("wrong_state", "This episode has no main doctor to replace."))?;
            let is_pending = AssignmentRequest::query()
                .filter(AssignmentRequest::episode_id.eq(case.episode.id))
                .filter(
                    AssignmentRequest::kind.eq(RequestKind::ChangeDoctor)
                        & AssignmentRequest::status.eq(RequestStatus::Pending),
                )
                .exists()
                .await?;
            if is_pending {
                return Err(Refusal::new("wrong_state", "Another request for this episode is still open.").into());
            }
            if input.doctor_id == current || case.patient.account_id == Some(input.doctor_id) {
                invalid!(doctor_id => "Choose another doctor.");
            }
            require_room(input.doctor_id).await?;

            let request = create!(AssignmentRequest {
                patient_id: case.patient.id,
                episode_id: case.episode.id,
                kind: RequestKind::ChangeDoctor,
                reason: input.reason.clone(),
                status: RequestStatus::Pending,
                requested_by: account.id,
                from_account_id: current,
                to_account_id: input.doctor_id,
            })
            .await?;
            log(account, actor, case, "ASSIGNMENT_CHANGE_REQUESTED", &request).await?;
            tell_deciders(&request, current).await?;

            Ok(request.id)
        },
    ))
    .await?;

    AssignmentRequest::find_or_fail(id).await
}

/// Who decides one request.
#[derive(Clone, Copy, Debug)]
pub struct Decider {
    pub account_id: i64,
    pub party: Party,
    /// The clinic has nobody else: the head decides about their own patient and must say why.
    pub is_self_approval: bool,
}

/// The head, or the second approver when it's about the head's own patient or record. `None` while nobody is head.
pub async fn decider(request: &AssignmentRequest, case: &Case) -> laravel::Result<Option<Decider>> {
    let heads = laravel::resolve::<dyn Heads>().await?;
    let Some(head) = heads.current().await? else {
        return Ok(None);
    };

    let is_involved = |id: i64| request.from_account_id == Some(id) || case.patient.account_id == Some(id);
    let is_head_involved = is_involved(head.account_id) || head.acting_for_id.is_some_and(is_involved);
    let second = heads.second_approver().await?.filter(|&id| !is_involved(id));

    Ok(Some(match second {
        Some(account_id) if is_head_involved => Decider {
            account_id,
            party: Party::SecondApprover,
            is_self_approval: false,
        },
        _ => Decider {
            account_id: head.account_id,
            party: Party::DepartmentHead,
            is_self_approval: is_head_involved,
        },
    }))
}

pub async fn write_handover(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    request_id: Uuid,
    note: String,
) -> laravel::Result<AssignmentRequest> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut request = AssignmentRequest::find_or_fail(request_id).await?;
        if request.handover_note.as_deref() == Some(note.as_str()) {
            return Ok(request);
        }
        require_pending(&request)?;

        update!(request {
            handover_note: note,
            handover_by: account.id,
        })
        .await?;
        log(account, actor, case, "ASSIGNMENT_HANDOVER_WRITTEN", &request).await?;

        Ok(request)
    })
    .await
}

pub async fn reject(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    request_id: Uuid,
    reason: String,
) -> laravel::Result<AssignmentRequest> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut request = AssignmentRequest::find_or_fail(request_id).await?;
        if request.status == RequestStatus::Rejected {
            return Ok(request);
        }
        require_pending(&request)?;

        update!(request {
            status: RequestStatus::Rejected,
            decided_by: account.id,
            decided_at: laravel::now(),
            decision_reason: reason,
        })
        .await?;
        log(account, actor, case, "ASSIGNMENT_CHANGE_REJECTED", &request).await?;
        let news = notice(
            "doctor_change.rejected",
            "Không đổi bác sĩ chính",
            "Yêu cầu đổi bác sĩ bị từ chối. Mở ứng dụng để xem lý do.",
        );
        notify::account(request.requested_by, &news).await?;

        Ok(request)
    })
    .await
}

/// Ends one assignment and begins the other at the same moment. Pending proposals move along; drafts already belong to
/// the episode.
pub async fn approve(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    request_id: Uuid,
    reason: Option<String>,
) -> laravel::Result<AssignmentRequest> {
    Box::pin(db::transaction(async |_| {
        case.lock().await?;
        let mut request = AssignmentRequest::find_or_fail(request_id).await?;
        if request.status == RequestStatus::Approved {
            return Ok(request);
        }
        require_pending(&request)?;
        case.require_active()?;
        if request.handover_note.is_none() {
            return Err(Refusal::new("handover_required", "The handover isn't written yet.").into());
        }
        let (Some(old), Some(new)) = (request.from_account_id, request.to_account_id) else {
            laravel::abort!(404);
        };
        if case.main_doctor_id().await? != Some(old) {
            return Err(Refusal::new("wrong_state", "The main doctor has already changed.").into());
        }
        require_room(new).await?;

        let is_self_approval = decider(&request, case).await?.is_some_and(|it| it.is_self_approval);
        replace(account, actor, case, &request, (old, new)).await?;
        update!(request {
            status: RequestStatus::Approved,
            decided_by: account.id,
            decided_at: laravel::now(),
            decision_reason: reason,
        })
        .await?;
        if is_self_approval {
            log(account, actor, case, "SELF_APPROVED_NO_SECOND_PERSON", &request).await?;
        }
        tell_everybody(case, &request).await?;

        Ok(request)
    }))
    .await
}

async fn replace(
    account: &Account,
    actor: Actor,
    case: &Case,
    request: &AssignmentRequest,
    (old, new): (i64, i64),
) -> laravel::Result<()> {
    let now = laravel::now();
    let mut ending = Assignment::query()
        .filter(Assignment::episode_id.eq(case.episode.id) & Assignment::doctor_id.eq(old))
        .filter(Assignment::ended_at.is_null())
        .first_or_fail()
        .await?;
    update!(ending {
        ended_at: &now,
        end_reason: request.reason.clone(),
        approved_by: account.id,
        handover_note: request.handover_note.clone(),
    })
    .await?;
    let beginning = create!(Assignment {
        episode_id: case.episode.id,
        doctor_id: new,
        assign_role: AssignRole::Primary,
        started_at: &now,
        created_by: request.requested_by,
        approved_by: account.id,
    })
    .await?;

    for (action, assignment) in [("ASSIGNMENT_ENDED", &ending), ("ASSIGNMENT_CREATED", &beginning)] {
        actor
            .entry(account, action)
            .patient(case.patient.id)
            .episode(case.episode.id)
            .entity("assignment", assignment.id)
            .record()
            .await?;
    }
    let proposals = Proposal::query()
        .filter(Proposal::episode_id.eq(case.episode.id) & Proposal::status.eq(ProposalStatus::Pending));
    update!(proposals { doctor_id: new }).await?;
    // Booked visits sit in the old doctor's shifts. None is cancelled: the reception finds each a time with the new
    // doctor. A planned one has no shift yet, so it simply moves along...
    for mut visit in bookings::upcoming_visits(case.episode.id).await? {
        if visit.status == VisitStatus::Planned {
            update!(visit { doctor_id: new }).await?;
        } else if visit.doctor_id == old {
            call_tasks::add(case.patient.id, CallTaskKind::Rebook, Subject::visit(visit.id)).await?;
        }
    }

    Ok(())
}

fn require_pending(request: &AssignmentRequest) -> Result<(), Refusal> {
    if request.status == RequestStatus::Pending {
        return Ok(());
    }

    Err(Refusal::new("wrong_state", "This request is already decided."))
}

/// The head sets how many episodes each doctor takes. Without a number the doctor gets nobody.
async fn require_room(doctor_id: i64) -> laravel::Result<()> {
    // Two requests for the last place wait for each other here...
    let doctor = Doctor::query().lock_for_update().find(doctor_id).await?;
    let is_active = Account::find(doctor_id)
        .await?
        .is_some_and(|it| it.status == AccountStatus::Active);
    let Some(doctor) = doctor.filter(|_| is_active) else {
        invalid!(doctor_id => "Choose a doctor of the clinic.");
    };

    let open_episodes = Assignment::query()
        .filter(Assignment::doctor_id.eq(doctor_id) & Assignment::ended_at.is_null())
        .count()
        .await?;
    if u64::try_from(doctor.max_patients.unwrap_or_default())? <= open_episodes {
        return Err(Refusal::new("doctor_full", "This doctor can't take another patient.").into());
    }

    Ok(())
}

async fn log(
    account: &Account,
    actor: Actor,
    case: &Case,
    action: &str,
    request: &AssignmentRequest,
) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("assignment_request", request.id)
        .record()
        .await
}

async fn tell_deciders(request: &AssignmentRequest, old_doctor: i64) -> laravel::Result<()> {
    let handover = notice(
        "doctor_change.handover_needed",
        "Cần viết bàn giao",
        "Có yêu cầu đổi bác sĩ cho một người bệnh của bạn. Mở ứng dụng để viết bàn giao.",
    );
    notify::account(old_doctor, &handover).await?;

    let episode = TreatmentEpisode::find_or_fail(request.episode_id.or_abort(404)?).await?;
    let case = Case::load(episode.id).await?;
    let news = notice(
        "doctor_change.requested",
        "Yêu cầu đổi bác sĩ chính",
        "Có yêu cầu đổi bác sĩ chính chờ duyệt. Mở ứng dụng để xem.",
    );
    match decider(request, &case).await? {
        Some(decider) => notify::account(decider.account_id, &news).await,
        None => Ok(()),
    }
}

async fn tell_everybody(case: &Case, request: &AssignmentRequest) -> laravel::Result<()> {
    let news = notice(
        "doctor_change.approved",
        "Đã đổi bác sĩ chính",
        "Bác sĩ chính đã đổi. Mở ứng dụng để xem.",
    );
    let mut staff = case.therapist_ids().await?;
    staff.extend(
        [
            Some(request.requested_by),
            request.from_account_id,
            request.to_account_id,
        ]
        .into_iter()
        .flatten(),
    );
    notify::accounts(staff, &news).await?;

    let is_told = notify::patient_side(&case.patient, CaregiverGroup::Schedule, &news).await?;
    if !is_told {
        call_tasks::add(
            case.patient.id,
            CallTaskKind::TellChange,
            Subject::episode(case.episode.id),
        )
        .await?;
    }

    Ok(())
}
