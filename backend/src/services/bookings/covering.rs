//! Another doctor sees the patient once. The main doctor stays the same.

use laravel::db;
use laravel::model::update;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;

use super::visits::{locked, log, require_booked};
use crate::models::{Account, CallTaskKind, Doctor, Patient, PatientChoice, Visit};
use crate::port::caregivers::CaregiverGroup;
use crate::port::shifts::Shifts;
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::Actor;
use crate::services::notify::{self, notice};
use crate::services::refusal::Refusal;
use crate::services::settings::number_if_set;

pub async fn assign(
    account: &Account,
    actor: Actor,
    patient: &Patient,
    visit_id: Uuid,
    doctor_id: i64,
) -> laravel::Result<Visit> {
    db::transaction(async |_| {
        let mut visit = locked(visit_id).await?;
        if visit.covering_doctor_id == Some(doctor_id) {
            return Ok(visit);
        }
        require_booked(&visit)?;
        let starts_at = visit.scheduled_at.or_abort(404)?;
        let is_possible = Doctor::find(doctor_id).await?.is_some()
            && doctor_id != visit.doctor_id
            && patient.account_id != Some(doctor_id);
        if !is_possible {
            invalid!(doctor_id => "This doctor can't cover this visit.");
        }
        let shifts = laravel::resolve::<dyn Shifts>().await?;
        if !shifts.is_working(doctor_id, starts_at).await? {
            return Err(Refusal::new("shift_not_confirmed", "This doctor has no confirmed shift then.").into());
        }

        let earlier = visit.covering_doctor_id;
        update!(visit {
            covering_doctor_id: doctor_id,
            patient_choice: PatientChoice::Waiting,
        })
        .await?;
        log(account, actor, "VISIT_COVERED", &visit).await?;
        call_tasks::finish(CallTaskKind::Rebook, Subject::visit(visit.id), account).await?;
        ask_patient(patient, &visit).await?;
        tell_doctors(&visit, earlier).await?;

        Ok(visit)
    })
    .await
}

/// Keeps the day with the covering doctor, or says the patient wants another day with their own. The visit itself moves
/// only when somebody picks a new time, so until then the old booking stands.
pub async fn choose(account: &Account, actor: Actor, visit_id: Uuid, choice: PatientChoice) -> laravel::Result<Visit> {
    if choice == PatientChoice::Waiting {
        invalid!(choice => "Choose to keep the day or to move.");
    }

    db::transaction(async |_| {
        let mut visit = locked(visit_id).await?;
        if visit.patient_choice == Some(choice) {
            return Ok(visit);
        }
        require_booked(&visit)?;
        let is_over = visit.scheduled_at.is_none_or(|at| at <= laravel::now().timestamp());
        if visit.patient_choice.is_none() || is_over {
            return Err(Refusal::new("wrong_state", "There is nothing to choose for this visit.").into());
        }

        update!(visit { patient_choice: choice }).await?;
        log(account, actor, "APPOINTMENT_CHANGED", &visit).await?;
        call_tasks::finish(CallTaskKind::ChooseDay, Subject::visit(visit.id), account).await?;
        // Close to the visit the patient can't pick a time themselves, so the reception phones them...
        let about = Subject::visit(visit.id);
        if choice == PatientChoice::Reschedule {
            call_tasks::add(visit.patient_id, CallTaskKind::Rebook, about).await?;
        } else {
            call_tasks::finish(CallTaskKind::Rebook, about, account).await?;
        }
        tell_doctors(&visit, None).await?;

        Ok(visit)
    })
    .await
}

/// Whether there's too little time left to count on a notice in the application. Without the clinic's number, always.
pub async fn is_soon(starts_at: Option<Timestamp>) -> laravel::Result<bool> {
    let Some(starts_at) = starts_at else {
        return Ok(false);
    };
    let Some(hours) = number_if_set("late_change_hours").await? else {
        return Ok(true);
    };

    Ok(laravel::now().timestamp().plus(hours.hours()) > starts_at)
}

async fn ask_patient(patient: &Patient, visit: &Visit) -> laravel::Result<()> {
    let question = notice(
        "visit.choose_day",
        "Bác sĩ khám thay",
        "Bác sĩ của bạn vắng hôm đó. Mở ứng dụng để giữ ngày với bác sĩ khám thay hoặc dời ngày. Không trả lời là giữ \
         ngày.",
    );
    let is_told = notify::patient_side(patient, CaregiverGroup::Schedule, &question).await?;
    if !is_told || is_soon(visit.scheduled_at).await? {
        call_tasks::add(patient.id, CallTaskKind::ChooseDay, Subject::visit(visit.id)).await?;
    }

    Ok(())
}

async fn tell_doctors(visit: &Visit, earlier: Option<i64>) -> laravel::Result<()> {
    let news = notice(
        "visit.covering",
        "Khám thay",
        "Một lần khám có bác sĩ khám thay hoặc đổi lựa chọn. Mở ứng dụng để xem.",
    );
    let doctors = [Some(visit.doctor_id), visit.covering_doctor_id, earlier];

    notify::accounts(doctors.into_iter().flatten(), &news).await
}
