use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::Serialize;

use super::covering::is_soon;
use crate::models::{
    BookingKind, CancelReason, Patient, SessionStatus, TherapySession, TreatmentEpisode, Visit, VisitStatus,
};
use crate::services::care_access::{Actor, Party};
use crate::services::clinic_time;
use crate::services::people::{AccountRef, PatientRef, People};

/// A visit or a session, as the patient's own calendar shows it.
#[derive(Serialize)]
pub struct Appointment {
    kind: BookingKind,
    id: Uuid,
    patient: PatientRef,
    staff: AccountRef,
    starts_at: Timestamp,
    ends_at: Timestamp,
    status: &'static str,
    may_change: bool,
}

struct Row {
    kind: BookingKind,
    id: Uuid,
    staff_id: i64,
    starts_at: Timestamp,
    ends_at: Timestamp,
    status: &'static str,
}

/// Everything from this day on, earliest first, without the times that were moved.
pub async fn of(patient: &Patient, actor: Actor, from: Date) -> laravel::Result<Vec<Appointment>> {
    let from = clinic_time::start_of(from)?;
    let mut rows = visits(patient, from).await?;
    rows.extend(sessions(patient, from).await?);
    rows.sort_by_key(|it| it.starts_at);
    let people = People::load(rows.iter().map(|it| it.staff_id), [patient.id]).await?;

    let mut appointments = Vec::with_capacity(rows.len());
    for row in rows {
        appointments.push(Appointment {
            may_change: actor.party == Party::Decider
                && row.status == "booked"
                && !is_soon(Some(row.starts_at)).await?,
            patient: people.patient(patient.id)?,
            staff: people.account(row.staff_id)?,
            kind: row.kind,
            id: row.id,
            starts_at: row.starts_at,
            ends_at: row.ends_at,
            status: row.status,
        });
    }

    Ok(appointments)
}

async fn visits(patient: &Patient, from: Timestamp) -> laravel::Result<Vec<Row>> {
    let visits = Visit::query()
        .filter(Visit::patient_id.eq(patient.id) & Visit::scheduled_at.ge(from))
        .filter(Visit::cancel_reason.is_null() | Visit::cancel_reason.ne(CancelReason::Rescheduled))
        .get()
        .await?;

    Ok(visits
        .into_iter()
        .filter_map(|it| {
            let starts_at = it.scheduled_at?;

            Some(Row {
                kind: BookingKind::Visit,
                id: it.id,
                staff_id: it.covering_doctor_id.unwrap_or(it.doctor_id),
                starts_at,
                ends_at: it.ends_at.unwrap_or(starts_at),
                status: match it.status {
                    VisitStatus::Planned => "planned",
                    VisitStatus::Booked => "booked",
                    VisitStatus::CheckedIn => "checked_in",
                    VisitStatus::Completed => "completed",
                    VisitStatus::Missed => "missed",
                    VisitStatus::Cancelled => "cancelled",
                },
            })
        })
        .collect())
}

async fn sessions(patient: &Patient, from: Timestamp) -> laravel::Result<Vec<Row>> {
    let episodes = TreatmentEpisode::query()
        .filter(TreatmentEpisode::patient_id.eq(patient.id))
        .pluck(TreatmentEpisode::id)
        .await?;
    let sessions = TherapySession::query()
        .filter(TherapySession::episode_id.is_in(episodes) & TherapySession::starts_at.ge(from))
        .filter(TherapySession::cancel_reason.is_null() | TherapySession::cancel_reason.ne(CancelReason::Rescheduled))
        .get()
        .await?;

    Ok(sessions
        .into_iter()
        .map(|it| Row {
            kind: BookingKind::TherapySession,
            id: it.id,
            staff_id: it.covering_therapist_id.unwrap_or(it.therapist_id),
            starts_at: it.starts_at,
            ends_at: it.ends_at,
            status: match it.status {
                SessionStatus::Booked => "booked",
                SessionStatus::CheckedIn => "checked_in",
                SessionStatus::Recorded => "recorded",
                SessionStatus::NotDone => "not_done",
                SessionStatus::Missed => "missed",
                SessionStatus::Cancelled => "cancelled",
            },
        })
        .collect())
}
