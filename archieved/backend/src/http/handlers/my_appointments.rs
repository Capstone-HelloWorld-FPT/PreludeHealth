use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;
use serde_json::{Value, json};

use crate::models::{Account, Patient};
use crate::port::caregivers::CaregiverGroup;
use crate::services::bookings::appointments;
use crate::services::care_access::{self, Party};
use crate::services::clinic_time;

#[laravel::query]
pub struct AppointmentQuery {
    /// Left out for the patient's own calendar.
    pub patient_id: Option<Uuid>,
    pub from: Option<Date>,
}

pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<AppointmentQuery>,
) -> laravel::Result<Json<Value>> {
    let patient = match query.patient_id {
        Some(id) => Patient::find_or_fail(id).await?,
        None => Patient::query()
            .filter(Patient::account_id.eq(account.id))
            .first()
            .await?
            .or_abort(404)?,
    };
    let actor = care_access::require(
        &account,
        &patient,
        &[
            Party::Decider,
            Party::Patient,
            Party::Caregiver(CaregiverGroup::Schedule),
        ],
        ("patient", patient.id),
    )
    .await?;
    let from = query.from.unwrap_or_else(clinic_time::today);

    Ok(Json(
        json!({ "appointments": appointments::of(&patient, actor, from).await? }),
    ))
}
