use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{Account, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_publishing;

/// Submits an open draft from Prelude Studio into the Web Management review queue.
pub async fn store(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::edit, ()).await?;
    guideline_publishing::submit(&revision, &account).await?;

    Ok(NoContent)
}

/// Pulls an unreviewed submission back to draft in Prelude Studio.
pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::edit, ()).await?;
    guideline_publishing::withdraw_submission(&revision).await?;

    Ok(NoContent)
}
