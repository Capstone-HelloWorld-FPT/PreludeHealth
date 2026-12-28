use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use super::roadmap_pauses::Reason;
use crate::models::{Account, RoadmapVersion};
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::roadmaps::{changes, view};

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
    let version = changes::keep(&account, actor, &mut case, id, input.reason).await?;

    Ok(Json(json!({ "roadmap": view::one(version).await? })))
}
