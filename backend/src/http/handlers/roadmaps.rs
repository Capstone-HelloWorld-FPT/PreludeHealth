use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::Account;
use crate::port::caregivers::CaregiverGroup;
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::roadmaps::{approved_version, view};
use crate::services::treatment_consents;

/// The version in use. A draft never shows up here.
pub async fn show(
    Authenticated(account): Authenticated<Account>,
    Params(episode_id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let case = Case::load(episode_id).await?;
    let actor = case
        .require(
            &account,
            &[
                Party::MainDoctor(Permission::PatientsRoadmapsView),
                Party::CoveringDoctor(Permission::PatientsRoadmapsView),
                Party::Therapist(Permission::PatientsRoadmapsView),
                Party::CoveringTherapist(Permission::PatientsRoadmapsView),
                Party::DepartmentHead,
                Party::Patient,
                Party::Decider,
                Party::Caregiver(CaregiverGroup::Roadmap),
            ],
            ("treatment_episode", episode_id),
        )
        .await?;
    if actor.party == Party::DepartmentHead {
        case.log_head_view(&account, actor).await?;
    }

    let Some(version) = approved_version(episode_id).await? else {
        return Ok(Json(json!({ "roadmap": null, "is_treatment_agreed": false })));
    };
    let is_treatment_agreed = treatment_consents::is_agreed(&version).await?;

    Ok(Json(json!({
        "roadmap": view::one(version).await?,
        "is_treatment_agreed": is_treatment_agreed,
    })))
}
