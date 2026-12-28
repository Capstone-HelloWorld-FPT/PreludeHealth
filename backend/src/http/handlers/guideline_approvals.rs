use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{Account, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_publishing;

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::review, ()).await?;
    guideline_publishing::approve(&revision, &account).await?;

    Ok(NoContent)
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::review, ()).await?;
    guideline_publishing::reopen(&revision, &account, None).await?;

    Ok(NoContent)
}
