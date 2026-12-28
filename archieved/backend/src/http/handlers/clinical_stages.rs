use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::models::{Account, ClinicalRecord};
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::examinations;
use crate::services::permissions::Permission;

#[laravel::input]
#[validate(authenticated)]
pub struct StageDecision {
    pub confirmed: bool,
    pub reason: Option<String>,
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<StageDecision>,
) -> laravel::Result<Json<Value>> {
    let record = ClinicalRecord::find_or_fail(id).await?;
    let mut case = Case::load(record.episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::MainDoctor(Permission::PatientsRoadmapsApprove)],
            ("clinical_record", id),
        )
        .await?;
    let reason = input.reason.filter(|it| !it.trim().is_empty());
    if !input.confirmed && reason.is_none() {
        invalid!(reason => "Say why you reject this stage.");
    }
    let record = Box::pin(examinations::decide_stage(
        &account,
        actor,
        &mut case,
        id,
        (input.confirmed, reason),
    ))
    .await?;

    Ok(Json(json!({ "examination": examinations::view(record).await? })))
}
