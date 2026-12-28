use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{Account, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_publishing;

/// Publishing goes on in the background; `GET /guidelines/{guideline}` tells how far it is.
pub async fn store(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<StatusCode> {
    account.authorize(GuidelinePolicy::publish, ()).await?;
    guideline_publishing::request(&revision, &account).await?;

    Ok(StatusCode::ACCEPTED)
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::archive, ()).await?;
    guideline_publishing::archive(&revision).await?;

    Ok(NoContent)
}
