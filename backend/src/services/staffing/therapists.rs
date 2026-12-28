//! The therapist responsible for one skill: at most one at a time, changed in one step.

use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;
use laravel::validation::invalid;

use super::candidates;
use super::orders::log;
use crate::models::{Account, AssignRole, Assignment, CallTaskKind, OrderKind, OrderStatus, TherapyOrder};
use crate::port::caregivers::CaregiverGroup;
use crate::port::settings::{Settings, TherapistAssigner};
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::{Actor, Party};
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::permissions::Permission;
use crate::services::refusal::Refusal;
use crate::services::{bookings, client_requests};

#[laravel::input]
#[validate(authenticated)]
pub struct TherapistChange {
    pub client_key: Uuid,
    pub therapist_id: i64,
    #[validate(required)]
    pub reason: String,
}

/// The one party the head lets assign therapists; the other one is refused.
pub async fn assigner() -> laravel::Result<Party> {
    let choices = laravel::resolve::<dyn Settings>().await?.choices().await?;

    Ok(match choices.therapist_assigned_by {
        TherapistAssigner::Receptionist => Party::Reception(Permission::AppointmentsStaffAssign),
        TherapistAssigner::MainDoctor => Party::MainDoctor(Permission::PatientsTherapyOrdersManage),
    })
}

pub async fn open_assignment(order: &TherapyOrder) -> laravel::Result<Option<Assignment>> {
    Assignment::query()
        .filter(Assignment::episode_id.eq(order.episode_id) & Assignment::skill.eq(order.skill))
        .filter(Assignment::ended_at.is_null() & Assignment::therapist_id.is_not_null())
        .filter(Assignment::is_assessment_only.eq(order.kind == OrderKind::Assessment))
        .first()
        .await
}

pub async fn assign(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    order_id: Uuid,
    therapist_id: i64,
) -> laravel::Result<TherapyOrder> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut order = TherapyOrder::find_or_fail(order_id).await?;
        let current = open_assignment(&order).await?;
        let has_this_therapist = current.as_ref().is_some_and(|it| it.therapist_id == Some(therapist_id));
        if order.status == OrderStatus::Assigned && has_this_therapist {
            return Ok(order);
        }
        if order.status != OrderStatus::Waiting && order.status != OrderStatus::Assigned {
            return Err(Refusal::new("wrong_state", "This order has ended.").into());
        }
        if current.is_some() && !has_this_therapist {
            return Err(Refusal::new(
                "already_assigned",
                "Another therapist is responsible for this skill. Change them instead.",
            )
            .into());
        }

        case.require_active()?;
        candidates::require(&order, &case.patient, therapist_id).await?;
        if current.is_none() {
            begin(account, actor, case, &order, therapist_id).await?;
        }
        update!(order {
            status: OrderStatus::Assigned,
        })
        .await?;
        tell_about(case, therapist_id).await?;

        Ok(order)
    })
    .await
}

pub async fn change(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    order_id: Uuid,
    input: TherapistChange,
) -> laravel::Result<TherapyOrder> {
    let id = client_requests::once(account, input.client_key, "therapist.change", async || {
        case.lock().await?;
        case.require_active()?;
        let order = TherapyOrder::find_or_fail(order_id).await?;
        let current = open_assignment(&order)
            .await?
            .ok_or_else(|| Refusal::new("wrong_state", "This order has no therapist yet."))?;
        if current.therapist_id == Some(input.therapist_id) {
            invalid!(therapist_id => "This therapist is already responsible.");
        }
        if current.handover_note.is_none() {
            return Err(Refusal::new("handover_required", "The handover isn't written yet.").into());
        }
        candidates::require(&order, &case.patient, input.therapist_id).await?;

        let leaving = current.therapist_id;
        end(account, actor, case, current, &input.reason).await?;
        begin(account, actor, case, &order, input.therapist_id).await?;
        if let Some(leaving) = leaving {
            rebook_sessions(case, &order, leaving).await?;
        }
        tell_about(case, input.therapist_id).await?;

        Ok(order.id)
    })
    .await?;

    TherapyOrder::find_or_fail(id).await
}

/// The leaving therapist writes it, or the main doctor when they can't.
pub async fn write_handover(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    order_id: Uuid,
    note: String,
) -> laravel::Result<()> {
    db::transaction(async |_| {
        case.lock().await?;
        let order = TherapyOrder::find_or_fail(order_id).await?;
        let mut assignment = open_assignment(&order)
            .await?
            .ok_or_else(|| Refusal::new("wrong_state", "This order has no therapist now."))?;
        if matches!(actor.party, Party::Therapist(_)) && assignment.therapist_id != Some(account.id) {
            laravel::abort!(403);
        }
        if assignment.handover_note.as_deref() == Some(note.as_str()) {
            return Ok(());
        }

        update!(assignment { handover_note: note }).await?;
        log(account, actor, case, "THERAPIST_HANDOVER_WRITTEN", &order).await
    })
    .await
}

/// What the previous therapist left for the one responsible now, or the note being written.
pub async fn handover(order: &TherapyOrder) -> laravel::Result<Option<String>> {
    if let Some(note) = open_assignment(order).await?.and_then(|it| it.handover_note) {
        return Ok(Some(note));
    }

    let previous = Assignment::query()
        .filter(Assignment::episode_id.eq(order.episode_id) & Assignment::skill.eq(order.skill))
        .filter(Assignment::ended_at.is_not_null() & Assignment::handover_note.is_not_null())
        .order_by(Assignment::ended_at.desc())
        .first()
        .await?;

    Ok(previous.and_then(|it| it.handover_note))
}

async fn begin(
    account: &Account,
    actor: Actor,
    case: &Case,
    order: &TherapyOrder,
    therapist_id: i64,
) -> laravel::Result<()> {
    let assignment = create!(Assignment {
        episode_id: case.episode.id,
        therapist_id: therapist_id,
        assign_role: AssignRole::Primary,
        order_id: order.id,
        skill: order.skill,
        is_assessment_only: order.kind == OrderKind::Assessment,
        started_at: laravel::now(),
        created_by: account.id,
    })
    .await?;

    log_assignment(account, actor, case, "THERAPIST_ASSIGNMENT_CREATED", &assignment).await
}

/// The therapist loses access in the same transaction.
pub(super) async fn end(
    account: &Account,
    actor: Actor,
    case: &Case,
    mut assignment: Assignment,
    reason: &str,
) -> laravel::Result<()> {
    update!(assignment {
        ended_at: laravel::now(),
        end_reason: reason,
    })
    .await?;

    log_assignment(account, actor, case, "THERAPIST_ASSIGNMENT_ENDED", &assignment).await
}

async fn log_assignment(
    account: &Account,
    actor: Actor,
    case: &Case,
    action: &str,
    assignment: &Assignment,
) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("assignment", assignment.id)
        .record()
        .await
}

/// Sessions sit in the leaving therapist's shifts. None is cancelled: the reception finds each a new time.
/// They keep the patient's other skills, and those sessions.
async fn rebook_sessions(case: &Case, order: &TherapyOrder, therapist_id: i64) -> laravel::Result<()> {
    let orders = TherapyOrder::query()
        .filter(TherapyOrder::episode_id.eq(order.episode_id))
        .filter(TherapyOrder::skill.eq(order.skill) & TherapyOrder::kind.eq(order.kind))
        .pluck(TherapyOrder::id)
        .await?;

    for session in bookings::upcoming_sessions(case.episode.id).await? {
        if session.therapist_id == therapist_id && orders.contains(&session.order_id) {
            call_tasks::add(case.patient.id, CallTaskKind::Rebook, Subject::session(session.id)).await?;
        }
    }

    Ok(())
}

async fn tell_about(case: &Case, therapist_id: i64) -> laravel::Result<()> {
    let for_therapist = notice(
        "therapist.assigned",
        "Người bệnh mới",
        "Bạn được phân công một người bệnh. Mở ứng dụng để xem chỉ định và bàn giao.",
    );
    notify::account(therapist_id, &for_therapist).await?;
    let news = notice(
        "therapist.changed",
        "Đã xếp KTV",
        "KTV phụ trách đã được xếp. Mở ứng dụng để xem.",
    );
    notify::accounts(case.main_doctor_id().await?, &news).await?;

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
