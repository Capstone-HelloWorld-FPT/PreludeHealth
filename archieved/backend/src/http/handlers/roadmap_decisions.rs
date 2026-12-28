use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::models::{Account, RoadmapVersion};
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::roadmaps::{approval, view};

#[laravel::input]
#[validate(authenticated)]
pub struct Decision {
    pub approved: bool,
    pub reason: Option<String>,
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Decision>,
) -> laravel::Result<Json<Value>> {
    let version = RoadmapVersion::find_or_fail(id).await?;
    let mut case = Case::load(version.episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::MainDoctor(Permission::PatientsRoadmapsApprove)],
            ("roadmap_version", id),
        )
        .await?;

    let version = if input.approved {
        approval::approve(&account, actor, &mut case, id).await?
    } else {
        let Some(reason) = input.reason.filter(|it| !it.trim().is_empty()) else {
            invalid!(reason => "Say why you reject this draft.");
        };
        approval::reject(&account, actor, &mut case, id, reason).await?
    };

    Ok(Json(json!({ "roadmap": view::one(version).await? })))
}
