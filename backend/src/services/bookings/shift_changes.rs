//! What a changed shift means for the bookings in it. Nothing here cancels one.

use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{
    BookingKind, CallTaskKind, Doctor, Patient, SessionStatus, TherapistSkill, TherapyOrder, TherapySession,
    TreatmentEpisode, Visit, VisitStatus,
};
use crate::port::bookings::AffectedBooking;
use crate::port::shifts::Shifts;
use crate::services::call_tasks::{self, Subject};

pub async fn affected_by(
    shift_id: Uuid,
    starts_at: Timestamp,
    ends_at: Timestamp,
) -> laravel::Result<Vec<AffectedBooking>> {
    let is_outside = |at: Timestamp| at < starts_at || at >= ends_at;
    let mut affected = Vec::new();

    for visit in visits_in(shift_id).await? {
        let Some(at) = visit.scheduled_at.filter(|&at| is_outside(at)) else {
            continue;
        };
        let doctors = Doctor::query().pluck(Doctor::account_id).await?;
        let patient = Patient::find_or_fail(visit.patient_id).await?;
        affected.push(AffectedBooking {
            kind: BookingKind::Visit,
            id: visit.id,
            patient_id: visit.patient_id,
            starts_at: at,
            possible_covers: working(doctors, at, &[Some(visit.doctor_id), patient.account_id]).await?,
        });
    }
    for session in sessions_in(shift_id).await? {
        if !is_outside(session.starts_at) {
            continue;
        }
        let order = TherapyOrder::find_or_fail(session.order_id).await?;
        let therapists = TherapistSkill::query()
            .filter(TherapistSkill::skill.eq(order.skill))
            .pluck(TherapistSkill::therapist_id)
            .await?;
        let episode = TreatmentEpisode::find_or_fail(session.episode_id).await?;
        let patient = Patient::find_or_fail(episode.patient_id).await?;
        let not = [Some(session.therapist_id), patient.account_id];
        affected.push(AffectedBooking {
            kind: BookingKind::TherapySession,
            id: session.id,
            patient_id: episode.patient_id,
            starts_at: session.starts_at,
            possible_covers: working(therapists, session.starts_at, &not).await?,
        });
    }

    Ok(affected)
}

pub async fn ask_to_rebook(shift_id: Uuid) -> laravel::Result<()> {
    for visit in visits_in(shift_id).await? {
        call_tasks::add(visit.patient_id, CallTaskKind::Rebook, Subject::visit(visit.id)).await?;
    }
    for session in sessions_in(shift_id).await? {
        let episode = TreatmentEpisode::find_or_fail(session.episode_id).await?;
        call_tasks::add(episode.patient_id, CallTaskKind::Rebook, Subject::session(session.id)).await?;
    }

    Ok(())
}

async fn visits_in(shift_id: Uuid) -> laravel::Result<Vec<Visit>> {
    Visit::query()
        .filter(Visit::shift_id.eq(shift_id) & Visit::status.eq(VisitStatus::Booked))
        .order_by(Visit::scheduled_at.asc())
        .get()
        .await
}

async fn sessions_in(shift_id: Uuid) -> laravel::Result<Vec<TherapySession>> {
    TherapySession::query()
        .filter(TherapySession::shift_id.eq(shift_id) & TherapySession::status.eq(SessionStatus::Booked))
        .order_by(TherapySession::starts_at.asc())
        .get()
        .await
}

async fn working(staff: Vec<i64>, at: Timestamp, except: &[Option<i64>]) -> laravel::Result<Vec<i64>> {
    let shifts = laravel::resolve::<dyn Shifts>().await?;
    let mut working = Vec::new();
    for id in staff {
        if !except.contains(&Some(id)) && shifts.is_working(id, at).await? {
            working.push(id);
        }
    }

    Ok(working)
}
