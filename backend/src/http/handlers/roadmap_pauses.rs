use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, RoadmapVersion};
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::roadmaps::{changes, view};

#[laravel::input]
#[validate(authenticated)]
pub struct Reason {
    #[validate(required)]
    pub reason: String,
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Reason>,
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
    let version = changes::pause(&account, actor, &mut case, id, input.reason).await?;

    Ok(Json(json!({ "roadmap": view::one(version).await? })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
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
    let version = changes::resume(&account, actor, &mut case, id).await?;

    Ok(Json(json!({ "roadmap": view::one(version).await? })))
}
