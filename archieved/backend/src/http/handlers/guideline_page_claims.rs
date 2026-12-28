use laravel::http::NoContent;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Account, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_drafts;

#[laravel::input]
#[validate(authorize(GuidelinePolicy::edit))]
pub struct StorePageClaim {
    #[validate(required, min_value(1))]
    pub first_page: i32,
    #[validate(required, min_value(1))]
    pub last_page: i32,
}

pub async fn index(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::view_any, ()).await?;
    let claims = guideline_drafts::active_claims(revision.id).await?;

    Ok(Json(json!({ "claims": claims })))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
    Valid(input): Valid<StorePageClaim>,
) -> laravel::Result<Json<Value>> {
    let claims = guideline_drafts::upsert_claim(&revision, &account, input.first_page, input.last_page).await?;

    Ok(Json(json!({ "claims": claims })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::edit, ()).await?;
    guideline_drafts::release_claim(&revision, &account).await?;

    Ok(NoContent)
}
