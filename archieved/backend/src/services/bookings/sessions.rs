use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use super::{Cancellation, NewTime, StatedReason, require_in_time, waitlist};
use crate::models::{
    Account, BookingKind, CallTaskKind, CancelReason, SessionStatus, TherapyOrder, TherapySession, TreatmentEpisode,
};
use crate::port::caregivers::CaregiverGroup;
use crate::port::shifts::Shifts;
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::people::{AccountRef, PatientRef, People};
use crate::services::refusal::Refusal;
use crate::services::settings::number_if_set;
use crate::services::staffing::therapists::open_assignment;

#[derive(Serialize)]
pub struct SessionBookingView {
    id: Uuid,
    patient: PatientRef,
    episode_id: Uuid,
    order_id: Uuid,
    therapist: AccountRef,
    covering_therapist: Option<AccountRef>,
    starts_at: Timestamp,
    ends_at: Timestamp,
    status: SessionStatus,
    is_assessment_only: bool,
}

pub async fn view(session: TherapySession) -> laravel::Result<SessionBookingView> {
    let episode = TreatmentEpisode::find_or_fail(session.episode_id).await?;
    let staff = [Some(session.therapist_id), session.covering_therapist_id];
    let people = People::load(staff.into_iter().flatten(), [episode.patient_id]).await?;

    Ok(SessionBookingView {
        patient: people.patient(episode.patient_id)?,
        therapist: people.account(session.therapist_id)?,
        covering_therapist: people.optional_account(session.covering_therapist_id)?,
        id: session.id,
        episode_id: session.episode_id,
        order_id: session.order_id,
        starts_at: session.starts_at,
        ends_at: session.ends_at,
        status: session.status,
        is_assessment_only: session.is_assessment_only,
    })
}

/// Moves the session to a free slot of the therapist responsible now. The old time is kept, as for visits.
pub async fn move_to(
    account: &Account,
    actor: Actor,
    case: &Case,
    session_id: Uuid,
    time: NewTime,
) -> laravel::Result<TherapySession> {
    db::transaction(async |_| {
        let mut session = locked(session_id).await?;
        if session.status == SessionStatus::Booked
            && session.shift_id == time.shift_id
            && session.starts_at == time.starts_at
        {
            return Ok(session);
        }
        require_booked(&session)?;
        require_in_time(actor, Some(session.starts_at)).await?;
        if time.starts_at <= laravel::now().timestamp() {
            invalid!(starts_at => "This time is over.");
        }

        let slot = laravel::resolve::<dyn Shifts>()
            .await?
            .hold_slot(time.shift_id, time.starts_at)
            .await?;
        let order = TherapyOrder::find_or_fail(session.order_id).await?;
        let therapist = open_assignment(&order).await?.and_then(|it| it.therapist_id);
        if therapist != Some(slot.account_id) {
            invalid!(shift_id => "Choose a shift of the patient's therapist.");
        }

        let (left, staff) = (session.starts_at, staff_of(&session));
        let therapist_left = session.therapist_id;
        let earlier = keep_old_time(account, &mut session).await?;
        update!(session {
            replaces_session_id: earlier,
            therapist_id: slot.account_id,
            covering_therapist_id: None::<i64>,
            shift_id: slot.shift_id,
            starts_at: slot.starts_at,
            ends_at: slot.ends_at,
        })
        .await?;
        log(account, actor, case, "APPOINTMENT_CHANGED", &session).await?;
        call_tasks::finish(CallTaskKind::Rebook, Subject::session(session.id), account).await?;
        tell_about(actor, case, &session, &staff, "Buổi tập đã đổi giờ").await?;
        waitlist::slot_is_free(BookingKind::TherapySession, therapist_left, left, case.patient.id).await?;

        Ok(session)
    })
    .await
}

async fn keep_old_time(account: &Account, session: &mut TherapySession) -> laravel::Result<Uuid> {
    let earlier = session.replaces_session_id;
    // The chain continues through the copy, and each session is replaced only once...
    update!(session {
        replaces_session_id: None::<Uuid>,
    })
    .await?;
    let copy = create!(TherapySession {
        episode_id: session.episode_id,
        order_id: session.order_id,
        therapist_id: session.therapist_id,
        covering_therapist_id: session.covering_therapist_id,
        shift_id: session.shift_id,
        starts_at: session.starts_at,
        ends_at: session.ends_at,
        status: SessionStatus::Cancelled,
        is_assessment_only: session.is_assessment_only,
        cancel_reason: CancelReason::Rescheduled,
        cancelled_by: account.id,
        cancelled_at: laravel::now(),
        replaces_session_id: earlier,
        created_by: session.created_by,
    })
    .await?;

    Ok(copy.id)
}

pub async fn cancel(
    account: &Account,
    actor: Actor,
    case: &Case,
    session_id: Uuid,
    input: Cancellation,
) -> laravel::Result<TherapySession> {
    if actor.is_patient_side() && input.reason == StatedReason::ClinicProblem {
        invalid!(reason => "Only the clinic reports its own problems.");
    }

    db::transaction(async |_| {
        let mut session = locked(session_id).await?;
        if session.status == SessionStatus::Cancelled {
            return Ok(session);
        }
        require_booked(&session)?;
        require_in_time(actor, Some(session.starts_at)).await?;

        update!(session {
            status: SessionStatus::Cancelled,
            cancel_reason: CancelReason::from(input.reason),
            cancel_note: input.note.clone(),
            cancelled_by: account.id,
            cancelled_at: laravel::now(),
        })
        .await?;
        log(account, actor, case, "SESSION_CANCELLED", &session).await?;
        call_tasks::finish_all(Subject::session(session.id), Some(account.id)).await?;
        tell_about(actor, case, &session, &[], "Buổi tập đã hủy").await?;
        waitlist::slot_is_free(
            BookingKind::TherapySession,
            session.therapist_id,
            session.starts_at,
            case.patient.id,
        )
        .await?;
        report_repeated_cancelling(case, &session).await?;

        Ok(session)
    })
    .await
}

/// Tells the main doctor when this session completes a run of sessions the patient cancelled.
async fn report_repeated_cancelling(case: &Case, session: &TherapySession) -> laravel::Result<()> {
    let Some(limit) = number_if_set("missed_sessions_limit").await? else {
        return Ok(());
    };
    let sessions = TherapySession::query()
        .filter(TherapySession::episode_id.eq(session.episode_id))
        .order_by(TherapySession::starts_at.asc())
        .order_by(TherapySession::id.asc())
        .get()
        .await?;
    let counted: Vec<&TherapySession> = sessions.iter().filter(|it| !is_not_patients_doing(it)).collect();
    let run = counted
        .split(|it| it.status != SessionStatus::Cancelled)
        .find(|run| run.iter().any(|it| it.id == session.id))
        .map_or(0, <[_]>::len);
    if i64::try_from(run)? < limit {
        return Ok(());
    }

    let news = notice(
        "session.cancelled_repeatedly",
        "Người bệnh hủy nhiều buổi liền",
        "Một người bệnh đã hủy nhiều buổi tập liền nhau. Mở ứng dụng để xem.",
    );
    notify::accounts(case.main_doctor_id().await?, &news).await?;

    call_tasks::add(
        case.patient.id,
        CallTaskKind::AskWhyCancelled,
        Subject::episode(case.episode.id),
    )
    .await
}

/// Cancelled by the clinic, or only moved.
fn is_not_patients_doing(session: &TherapySession) -> bool {
    matches!(
        session.cancel_reason,
        Some(CancelReason::ClinicProblem | CancelReason::Rescheduled | CancelReason::TreatmentStopped)
    )
}

async fn locked(session_id: Uuid) -> laravel::Result<TherapySession> {
    TherapySession::query().lock_for_update().find_or_fail(session_id).await
}

fn require_booked(session: &TherapySession) -> Result<(), Refusal> {
    if session.status == SessionStatus::Booked {
        return Ok(());
    }

    Err(Refusal::new("wrong_state", "Only a booked session can be changed."))
}

async fn log(
    account: &Account,
    actor: Actor,
    case: &Case,
    action: &str,
    session: &TherapySession,
) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("therapy_session", session.id)
        .record()
        .await
}

fn staff_of(session: &TherapySession) -> Vec<i64> {
    [Some(session.therapist_id), session.covering_therapist_id]
        .into_iter()
        .flatten()
        .collect()
}

/// `earlier` are the therapists who had the session before the change.
async fn tell_about(
    actor: Actor,
    case: &Case,
    session: &TherapySession,
    earlier: &[i64],
    title: &str,
) -> laravel::Result<()> {
    let news = notice("session.changed", title, "Lịch tập có thay đổi. Mở ứng dụng để xem.");
    notify::accounts(staff_of(session).into_iter().chain(earlier.iter().copied()), &news).await?;
    if actor.is_patient_side() {
        return Ok(());
    }

    let is_told = notify::patient_side(&case.patient, CaregiverGroup::Schedule, &news).await?;
    if !is_told || super::covering::is_soon(Some(session.starts_at)).await? {
        call_tasks::add(case.patient.id, CallTaskKind::TellChange, Subject::session(session.id)).await?;
    }

    Ok(())
}
