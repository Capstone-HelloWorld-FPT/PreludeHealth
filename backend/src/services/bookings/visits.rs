use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use laravel::validation::invalid;
use serde::Serialize;

use super::{Cancellation, NewTime, StatedReason, planned, require_in_time, waitlist};
use crate::models::{
    Account, BookingKind, CallTaskKind, CancelReason, Patient, PatientChoice, Visit, VisitKind, VisitStatus,
};
use crate::port::caregivers::CaregiverGroup;
use crate::port::settings::Settings;
use crate::port::shifts::{HeldSlot, Shifts};
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::{Actor, Party};
use crate::services::cases::Case;
use crate::services::notify::{self, notice};
use crate::services::people::{AccountRef, PatientRef, People};
use crate::services::refusal::Refusal;
use crate::services::{client_requests, clinic_time};

#[laravel::input]
#[validate(authenticated)]
pub struct NewVisit {
    pub client_key: Uuid,
    pub patient_id: Uuid,
    pub episode_id: Option<Uuid>,
    pub kind: VisitKind,
    pub shift_id: Option<Uuid>,
    pub starts_at: Option<Timestamp>,
    pub planned_week: Option<Date>,
}

#[derive(Serialize)]
pub struct VisitView {
    id: Uuid,
    patient: PatientRef,
    episode_id: Option<Uuid>,
    doctor: AccountRef,
    covering_doctor: Option<AccountRef>,
    kind: VisitKind,
    status: VisitStatus,
    starts_at: Option<Timestamp>,
    ends_at: Option<Timestamp>,
    planned_week: Option<Date>,
    patient_choice: Option<PatientChoice>,
    cancel_reason: Option<CancelReason>,
}

pub async fn view(visit: Visit) -> laravel::Result<VisitView> {
    views(vec![visit]).await?.pop().or_abort(404)
}

pub async fn views(visits: Vec<Visit>) -> laravel::Result<Vec<VisitView>> {
    let doctors = visits
        .iter()
        .flat_map(|it| [Some(it.doctor_id), it.covering_doctor_id].into_iter().flatten());
    let people = People::load(doctors, visits.iter().map(|it| it.patient_id)).await?;

    visits
        .into_iter()
        .map(|visit| {
            Ok(VisitView {
                patient: people.patient(visit.patient_id)?,
                doctor: people.account(visit.doctor_id)?,
                covering_doctor: people.optional_account(visit.covering_doctor_id)?,
                id: visit.id,
                episode_id: visit.episode_id,
                kind: visit.visit_kind,
                status: visit.status,
                starts_at: visit.scheduled_at,
                ends_at: visit.ends_at,
                planned_week: visit.planned_week,
                patient_choice: visit.patient_choice,
                cancel_reason: visit.cancel_reason,
            })
        })
        .collect()
}

/// Books a slot, or stores the week while no shift is confirmed for it yet.
pub async fn book(account: &Account, actor: Actor, patient: &Patient, input: NewVisit) -> laravel::Result<Visit> {
    let id = Box::pin(client_requests::once(
        account,
        input.client_key,
        "visit.book",
        async || {
            let doctor_id = doctor_for(patient, &input).await?;
            let tolerance_days = match input.kind {
                VisitKind::First => None,
                VisitKind::FollowUp | VisitKind::Review => Some(tolerance().await?),
            };

            let visit = match (input.shift_id, input.starts_at, input.planned_week) {
                (Some(shift_id), Some(starts_at), None) => {
                    let slot = hold(shift_id, starts_at, doctor_id).await?;
                    let day = clinic_time::date_of(slot.starts_at);
                    create!(Visit {
                        patient_id: patient.id,
                        episode_id: input.episode_id,
                        doctor_id: slot.account_id,
                        created_by: account.id,
                        visit_kind: input.kind,
                        status: VisitStatus::Booked,
                        shift_id: slot.shift_id,
                        scheduled_at: slot.starts_at,
                        ends_at: slot.ends_at,
                        tolerance_days: tolerance_days,
                        due_from: day,
                        due_until: day,
                    })
                    .await?
                }
                (None, None, Some(day)) => {
                    let Some(doctor_id) = doctor_id else {
                        invalid!(planned_week => "A first visit needs a slot.");
                    };
                    let monday = planned::monday_of(day);
                    if monday.plus(6.days()) < clinic_time::today() {
                        invalid!(planned_week => "This week is over.");
                    }
                    create!(Visit {
                        patient_id: patient.id,
                        episode_id: input.episode_id,
                        doctor_id: doctor_id,
                        created_by: account.id,
                        visit_kind: input.kind,
                        status: VisitStatus::Planned,
                        planned_week: monday,
                        tolerance_days: tolerance_days,
                        due_from: monday,
                        due_until: monday.plus(6.days()),
                    })
                    .await?
                }
                _ => invalid!(starts_at => "Send a shift with a time, or only a week."),
            };
            let action = match visit.status {
                VisitStatus::Planned => "FOLLOWUP_PLANNED",
                _ if visit.visit_kind == VisitKind::First => "VISIT_BOOKED",
                _ => "FOLLOWUP_BOOKED",
            };
            log(account, actor, action, &visit).await?;
            if visit.status == VisitStatus::Planned {
                planned::ask_when_week_has_shift(&visit).await?;
            }
            tell_about(actor, patient, &visit, &[], "Lịch khám mới").await?;

            Ok(visit.id)
        },
    ))
    .await?;

    Visit::find_or_fail(id).await
}

/// The main doctor of the episode. A first visit has none yet, so whoever owns the slot sees the patient.
async fn doctor_for(patient: &Patient, input: &NewVisit) -> laravel::Result<Option<i64>> {
    let Some(episode_id) = input.episode_id else {
        if input.kind != VisitKind::First {
            invalid!(episode_id => "A follow-up belongs to an episode.");
        }
        return Ok(None);
    };
    let mut case = Case::load(episode_id).await?;
    if case.patient.id != patient.id {
        invalid!(episode_id => "This episode belongs to another patient.");
    }
    case.lock().await?;
    case.require_active()?;

    match case.main_doctor_id().await? {
        Some(doctor) => Ok(Some(doctor)),
        None => Err(Refusal::new("wrong_state", "This episode has no main doctor yet.").into()),
    }
}

async fn tolerance() -> laravel::Result<i16> {
    let days = laravel::resolve::<dyn Settings>()
        .await?
        .number("follow_up_tolerance_days")
        .await?;

    Ok(i16::try_from(days)?)
}

/// Keeps the slot for the caller's transaction. It must be this doctor's, and still ahead.
async fn hold(shift_id: Uuid, starts_at: Timestamp, doctor_id: Option<i64>) -> laravel::Result<HeldSlot> {
    if starts_at <= laravel::now().timestamp() {
        invalid!(starts_at => "This time is over.");
    }
    let slot = laravel::resolve::<dyn Shifts>()
        .await?
        .hold_slot(shift_id, starts_at)
        .await?;
    if doctor_id.is_some_and(|id| id != slot.account_id) {
        invalid!(shift_id => "Choose a shift of the patient's main doctor.");
    }

    Ok(slot)
}

/// Moves the visit. Its id stays; the old time is kept as a cancelled visit that this one replaces.
pub async fn move_to(
    account: &Account,
    actor: Actor,
    patient: &Patient,
    visit_id: Uuid,
    time: NewTime,
) -> laravel::Result<Visit> {
    db::transaction(async |_| {
        let mut visit = locked(visit_id).await?;
        let is_same = visit.shift_id == Some(time.shift_id) && visit.scheduled_at == Some(time.starts_at);
        if visit.status == VisitStatus::Booked && is_same {
            return Ok(visit);
        }
        let was_planned = visit.status == VisitStatus::Planned;
        if !was_planned {
            require_booked(&visit)?;
            require_in_time(actor, visit.scheduled_at).await?;
        }
        let doctor_id = current_doctor(&visit).await?;
        let slot = hold(time.shift_id, time.starts_at, Some(doctor_id)).await?;
        let day = clinic_time::date_of(slot.starts_at);
        require_within_tolerance(actor, &visit, day)?;

        let (left, staff) = (visit.scheduled_at, staff_of(&visit));
        let doctor_left = visit.doctor_id;
        if !was_planned {
            let earlier = keep_old_time(account, &visit).await?;
            update!(visit {
                replaces_visit_id: earlier
            })
            .await?;
        }
        if matches!(actor.party, Party::MainDoctor(_)) {
            update!(visit {
                due_from: day,
                due_until: day,
            })
            .await?;
        }
        update!(visit {
            status: VisitStatus::Booked,
            doctor_id: slot.account_id,
            shift_id: slot.shift_id,
            scheduled_at: slot.starts_at,
            ends_at: slot.ends_at,
            covering_doctor_id: None::<i64>,
            patient_choice: None::<PatientChoice>,
        })
        .await?;
        let action = if was_planned {
            "FOLLOWUP_BOOKED"
        } else {
            "APPOINTMENT_CHANGED"
        };
        log(account, actor, action, &visit).await?;
        for kind in [CallTaskKind::BookPlanned, CallTaskKind::Rebook, CallTaskKind::ChooseDay] {
            call_tasks::finish(kind, Subject::visit(visit.id), account).await?;
        }
        tell_about(actor, patient, &visit, &staff, "Lịch khám đã đổi").await?;
        if let Some(left) = left {
            waitlist::slot_is_free(BookingKind::Visit, doctor_left, left, patient.id).await?;
        }

        Ok(visit)
    })
    .await
}

/// After a change of main doctor, the new one sees the patient.
async fn current_doctor(visit: &Visit) -> laravel::Result<i64> {
    let main_doctor = match visit.episode_id {
        Some(episode) => crate::services::cases::main_doctor_id(episode).await?,
        None => None,
    };

    Ok(main_doctor.unwrap_or(visit.doctor_id))
}

/// The main doctor may choose any day; everybody else stays near the day the doctor chose.
fn require_within_tolerance(actor: Actor, visit: &Visit, day: Date) -> Result<(), Refusal> {
    let (Some(from), Some(until), Some(tolerance)) = (visit.due_from, visit.due_until, visit.tolerance_days) else {
        return Ok(());
    };
    let tolerance = i64::from(tolerance).days();
    let is_near = from.minus(tolerance) <= day && day <= until.plus(tolerance);
    if is_near || matches!(actor.party, Party::MainDoctor(_)) {
        return Ok(());
    }

    Err(Refusal::new(
        "outside_tolerance",
        "This day is too far from the one the doctor chose.",
    ))
}

async fn keep_old_time(account: &Account, visit: &Visit) -> laravel::Result<Uuid> {
    let earlier = visit.replaces_visit_id;
    // The chain continues through the copy, and each visit is replaced only once...
    let mut visit = visit.clone();
    update!(visit {
        replaces_visit_id: None::<Uuid>
    })
    .await?;
    let copy = create!(Visit {
        patient_id: visit.patient_id,
        episode_id: visit.episode_id,
        doctor_id: visit.doctor_id,
        covering_doctor_id: visit.covering_doctor_id,
        created_by: visit.created_by,
        visit_kind: visit.visit_kind,
        status: VisitStatus::Cancelled,
        shift_id: visit.shift_id,
        scheduled_at: visit.scheduled_at,
        ends_at: visit.ends_at,
        patient_choice: visit.patient_choice,
        cancel_reason: CancelReason::Rescheduled,
        cancelled_by: account.id,
        cancelled_at: laravel::now(),
        replaces_visit_id: earlier,
    })
    .await?;

    Ok(copy.id)
}

pub async fn cancel(
    account: &Account,
    actor: Actor,
    patient: &Patient,
    visit_id: Uuid,
    input: Cancellation,
) -> laravel::Result<Visit> {
    if actor.is_patient_side() && input.reason == StatedReason::ClinicProblem {
        invalid!(reason => "Only the clinic reports its own problems.");
    }

    db::transaction(async |_| {
        let mut visit = locked(visit_id).await?;
        if visit.status == VisitStatus::Cancelled {
            return Ok(visit);
        }
        if visit.status != VisitStatus::Planned {
            require_booked(&visit)?;
        }
        require_in_time(actor, visit.scheduled_at).await?;

        update!(visit {
            status: VisitStatus::Cancelled,
            cancel_reason: CancelReason::from(input.reason),
            cancel_note: input.note.clone(),
            cancelled_by: account.id,
            cancelled_at: laravel::now(),
        })
        .await?;
        log(account, actor, "APPOINTMENT_CANCELLED", &visit).await?;
        call_tasks::finish_all(Subject::visit(visit.id), Some(account.id)).await?;
        tell_about(actor, patient, &visit, &[], "Lịch khám đã hủy").await?;
        if let Some(starts_at) = visit.scheduled_at {
            waitlist::slot_is_free(BookingKind::Visit, visit.doctor_id, starts_at, patient.id).await?;
        }

        Ok(visit)
    })
    .await
}

/// The patient arrived. Without an answer about the covering doctor, the day is kept.
pub async fn check_in(account: &Account, actor: Actor, visit_id: Uuid) -> laravel::Result<Visit> {
    db::transaction(async |_| {
        let mut visit = locked(visit_id).await?;
        if visit.status == VisitStatus::CheckedIn {
            return Ok(visit);
        }
        require_booked(&visit)?;
        if visit.scheduled_at.map(clinic_time::date_of) != Some(clinic_time::today()) {
            return Err(Refusal::new("wrong_state", "This visit isn't today.").into());
        }

        let choice = visit.patient_choice.map(|_| PatientChoice::KeepDay);
        update!(visit {
            status: VisitStatus::CheckedIn,
            checked_in_at: laravel::now(),
            patient_choice: choice,
        })
        .await?;
        log(account, actor, "VISIT_CHECKED_IN", &visit).await?;
        call_tasks::finish(CallTaskKind::ChooseDay, Subject::visit(visit.id), account).await?;

        Ok(visit)
    })
    .await
}

pub(super) async fn locked(visit_id: Uuid) -> laravel::Result<Visit> {
    Visit::query().lock_for_update().find_or_fail(visit_id).await
}

pub(super) fn require_booked(visit: &Visit) -> Result<(), Refusal> {
    if visit.status == VisitStatus::Booked {
        return Ok(());
    }

    Err(Refusal::new("wrong_state", "Only a booked visit can be changed."))
}

pub(super) async fn log(account: &Account, actor: Actor, action: &str, visit: &Visit) -> laravel::Result<()> {
    let entry = actor
        .entry(account, action)
        .patient(visit.patient_id)
        .entity("visit", visit.id);

    match visit.episode_id {
        Some(episode) => entry.episode(episode).record().await,
        None => entry.record().await,
    }
}

fn staff_of(visit: &Visit) -> Vec<i64> {
    [Some(visit.doctor_id), visit.covering_doctor_id]
        .into_iter()
        .flatten()
        .collect()
}

/// Tells the doctors, and the patient's side unless they did it themselves. Somebody the application can't reach is
/// phoned. `earlier` are the doctors who had the visit before the change.
async fn tell_about(
    actor: Actor,
    patient: &Patient,
    visit: &Visit,
    earlier: &[i64],
    title: &str,
) -> laravel::Result<()> {
    let news = notice("visit.changed", title, "Lịch khám có thay đổi. Mở ứng dụng để xem.");
    notify::accounts(staff_of(visit).into_iter().chain(earlier.iter().copied()), &news).await?;
    if actor.is_patient_side() {
        return Ok(());
    }

    let is_told = notify::patient_side(patient, CaregiverGroup::Schedule, &news).await?;
    let is_soon = super::covering::is_soon(visit.scheduled_at).await?;
    if visit.status != VisitStatus::Planned && (!is_told || is_soon) {
        call_tasks::add(patient.id, CallTaskKind::TellChange, Subject::visit(visit.id)).await?;
    }

    Ok(())
}
