use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, RoadmapVersion, RoadmapVersionStatus};
use crate::services::care_access::{Actor, Party};
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::roadmaps::{comparison, view};
use crate::services::treatment_consents::{self, ConsentView};

const MAIN_DOCTOR: Party = Party::MainDoctor(Permission::PatientsRoadmapsView);
const READERS: [Party; 2] = [MAIN_DOCTOR, Party::DepartmentHead];

pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Params(episode_id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let case = Case::load(episode_id).await?;
    let actor = case
        .require(&account, &READERS, ("treatment_episode", episode_id))
        .await?;
    if actor.party == Party::DepartmentHead {
        case.log_head_view(&account, actor).await?;
    }

    let versions = RoadmapVersion::query()
        .filter(RoadmapVersion::episode_id.eq(episode_id))
        .order_by(RoadmapVersion::version_no.desc())
        .get()
        .await?
        .into_iter()
        .filter(|version| may_read(actor, version))
        .collect();

    Ok(Json(json!({ "versions": view::many(versions).await? })))
}

pub async fn show(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<Json<Value>> {
    let version = RoadmapVersion::find_or_fail(id).await?;
    let case = Case::load(version.episode_id).await?;
    let entity = ("roadmap_version", id);
    let mut actor = case.require(&account, &READERS, entity).await?;
    if !may_read(actor, &version) {
        actor = case.require(&account, &[MAIN_DOCTOR], entity).await?;
    }
    if actor.party == Party::DepartmentHead {
        case.log_head_view(&account, actor).await?;
    }

    let treatment_consent = match treatment_consents::latest(&version).await? {
        Some(consent) => Some(ConsentView::new(consent).await?),
        None => None,
    };

    Ok(Json(json!({
        "changes_from_current": comparison::with_running(&version).await?,
        "treatment_consent": treatment_consent,
        "version": view::one(version).await?,
    })))
}

/// The head sees what was approved, never what is still being decided or was turned down.
fn may_read(actor: Actor, version: &RoadmapVersion) -> bool {
    actor.party == MAIN_DOCTOR
        || matches!(
            version.status,
            RoadmapVersionStatus::Approved | RoadmapVersionStatus::Archived
        )
}
