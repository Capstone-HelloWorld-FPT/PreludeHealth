use laravel::http::Created;
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, RoadmapVersion};
use crate::services::care_access::Party;
use crate::services::cases::Case;
use crate::services::permissions::Permission;
use crate::services::treatment_consents::{self, ConsentView, NewTreatmentConsent};

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Params(version_id): Params<Uuid>,
    Valid(input): Valid<NewTreatmentConsent>,
) -> laravel::Result<Created<Value>> {
    let version = RoadmapVersion::find_or_fail(version_id).await?;
    let mut case = Case::load(version.episode_id).await?;
    let actor = case
        .require(
            &account,
            &[
                Party::MainDoctor(Permission::PatientsRoadmapsApprove),
                Party::Reception(Permission::PatientsTreatmentConsentsRecord),
            ],
            ("roadmap_version", version_id),
        )
        .await?;
    let consent = Box::pin(treatment_consents::record(
        &account, actor, &mut case, version_id, input,
    ))
    .await?;

    Ok(Created(
        json!({ "treatment_consent": ConsentView::new(consent).await? }),
    ))
}
