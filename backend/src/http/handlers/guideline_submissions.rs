use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_publishing;

/// Submits an open draft from Prelude Studio into the Web Management review queue.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    user.authorize(GuidelinePolicy::edit, ()).await?;
    guideline_publishing::submit(&revision, &user).await?;

    Ok(NoContent)
}

/// Pulls an unreviewed submission back to draft in Prelude Studio.
pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    user.authorize(GuidelinePolicy::edit, ()).await?;
    guideline_publishing::withdraw_submission(&revision).await?;

    Ok(NoContent)
}
