//! Visits and therapy sessions in the calendar: booking, moving and cancelling them. No clinical data passes here.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::model::update;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{
    Account, BookingKind, CallTaskKind, CancelReason, SessionStatus, TherapyOrder, TherapySession, TreatmentEpisode,
    Visit, VisitStatus,
};
use crate::port::bookings::{AffectedBooking, Bookings};
use crate::port::caregivers::CaregiverGroup;
use crate::port::settings::Settings;
use crate::services::audit::Entry;
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::refusal::Refusal;

pub mod appointments;
pub mod covering;
pub mod planned;
pub mod sessions;
pub mod shift_changes;
pub mod visits;
pub mod waitlist;

/// What the API lets people choose when they cancel.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum StatedReason {
    Busy,
    Health,
    Transport,
    ClinicProblem,
    Other,
}

impl From<StatedReason> for CancelReason {
    fn from(reason: StatedReason) -> Self {
        match reason {
            StatedReason::Busy => Self::Busy,
            StatedReason::Health => Self::Health,
            StatedReason::Transport => Self::Transport,
            StatedReason::ClinicProblem => Self::ClinicProblem,
            StatedReason::Other => Self::Other,
        }
    }
}

#[laravel::input]
#[validate(authenticated)]
pub struct Cancellation {
    pub reason: StatedReason,
    pub note: Option<String>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct NewTime {
    pub shift_id: Uuid,
    pub starts_at: Timestamp,
}

pub async fn upcoming_visits(episode_id: Uuid) -> laravel::Result<Vec<Visit>> {
    Visit::query()
        .filter(Visit::episode_id.eq(episode_id) & Visit::status.is_in([VisitStatus::Booked, VisitStatus::Planned]))
        .filter(Visit::scheduled_at.is_null() | Visit::scheduled_at.gt(laravel::now()))
        .get()
        .await
}

pub async fn upcoming_sessions(episode_id: Uuid) -> laravel::Result<Vec<TherapySession>> {
    TherapySession::query()
        .filter(TherapySession::episode_id.eq(episode_id) & TherapySession::status.eq(SessionStatus::Booked))
        .filter(TherapySession::starts_at.gt(laravel::now()))
        .get()
        .await
}

/// Patients change their own bookings only while enough time is left; later the reception does it (BR-105-16).
async fn require_in_time(actor: Actor, starts_at: Option<Timestamp>) -> laravel::Result<()> {
    let Some(starts_at) = starts_at.filter(|_| actor.is_patient_side()) else {
        return Ok(());
    };
    let hours = laravel::resolve::<dyn Settings>()
        .await?
        .number("late_change_hours")
        .await?;
    if laravel::now().timestamp().plus(hours.hours()) > starts_at {
        return Err(Refusal::new(
            "too_late",
            "It's too late to change this here. Please phone the clinic.",
        )
        .into());
    }

    Ok(())
}

/// Frees the sessions still booked for an order the doctor cancelled, and tells the patient's side once.
pub async fn stop_sessions_of(case: &Case, order: &TherapyOrder, account: &Account) -> laravel::Result<()> {
    let mut first = None;
    for session in upcoming_sessions(order.episode_id).await? {
        if session.order_id == order.id {
            first = first.into_iter().chain([session.starts_at]).min();
            stop_session(session, case.patient.id, "Bác sĩ hủy chỉ định", Some(account.id)).await?;
        }
    }
    if first.is_none() {
        return Ok(());
    }

    let news = notice(
        "session.changed",
        "Buổi tập đã hủy",
        "Lịch tập có thay đổi. Mở ứng dụng để xem.",
    );
    let is_told = notify::patient_side(&case.patient, CaregiverGroup::Schedule, &news).await?;
    if !is_told || covering::is_soon(first).await? {
        let about = Subject::episode(case.episode.id);
        call_tasks::add(case.patient.id, CallTaskKind::TellChange, about).await?;
    }

    Ok(())
}

async fn stop_session(
    mut session: TherapySession,
    patient_id: Uuid,
    reason: &str,
    by: Option<i64>,
) -> laravel::Result<()> {
    update!(session {
        status: SessionStatus::Cancelled,
        cancel_reason: CancelReason::TreatmentStopped,
        cancel_note: reason,
        cancelled_at: laravel::now(),
        cancelled_by: by,
    })
    .await?;
    Entry::by_system("system", "SESSION_CANCELLED")
        .episode(session.episode_id)
        .entity("therapy_session", session.id)
        .record()
        .await?;
    call_tasks::finish_all(Subject::session(session.id), by).await?;
    waitlist::slot_is_free(
        BookingKind::TherapySession,
        session.therapist_id,
        session.starts_at,
        patient_id,
    )
    .await?;

    tell_staff([Some(session.therapist_id), session.covering_therapist_id]).await
}

async fn stop_visit(mut visit: Visit, reason: &str) -> laravel::Result<()> {
    update!(visit {
        status: VisitStatus::Cancelled,
        cancel_reason: CancelReason::TreatmentStopped,
        cancel_note: reason,
        cancelled_at: laravel::now(),
    })
    .await?;
    Entry::by_system("system", "APPOINTMENT_CANCELLED")
        .patient(visit.patient_id)
        .entity("visit", visit.id)
        .record()
        .await?;

    call_tasks::finish_all(Subject::visit(visit.id), None).await?;
    if let Some(starts_at) = visit.scheduled_at {
        waitlist::slot_is_free(BookingKind::Visit, visit.doctor_id, starts_at, visit.patient_id).await?;
    }

    tell_staff([Some(visit.doctor_id), visit.covering_doctor_id]).await
}

async fn tell_staff(staff: [Option<i64>; 2]) -> laravel::Result<()> {
    let news = notice(
        "booking.cancelled",
        "Lịch đã hủy",
        "Một lịch của bạn đã hủy. Mở ứng dụng để xem.",
    );

    notify::accounts(staff.into_iter().flatten(), &news).await
}

pub struct StoredBookings;

#[async_trait]
impl Bookings for StoredBookings {
    async fn cancel_upcoming(&self, episode_id: Uuid, reason: &str) -> laravel::Result<u64> {
        let visits = upcoming_visits(episode_id).await?;
        let sessions = upcoming_sessions(episode_id).await?;
        let cancelled = visits.len() + sessions.len();
        let patient_id = TreatmentEpisode::find_or_fail(episode_id).await?.patient_id;
        for visit in visits {
            stop_visit(visit, reason).await?;
        }
        for session in sessions {
            stop_session(session, patient_id, reason, None).await?;
        }

        Ok(u64::try_from(cancelled)?)
    }

    async fn affected_by(
        &self,
        shift_id: Uuid,
        starts_at: Timestamp,
        ends_at: Timestamp,
    ) -> laravel::Result<Vec<AffectedBooking>> {
        shift_changes::affected_by(shift_id, starts_at, ends_at).await
    }

    async fn ask_to_rebook(&self, shift_id: Uuid) -> laravel::Result<()> {
        shift_changes::ask_to_rebook(shift_id).await
    }

    async fn shift_confirmed(&self, doctor_id: i64, work_date: Date) -> laravel::Result<()> {
        planned::shift_confirmed(doctor_id, work_date).await
    }
}

#[singleton(as = dyn Bookings)]
async fn bookings() -> laravel::Result<StoredBookings> {
    Ok(StoredBookings)
}
