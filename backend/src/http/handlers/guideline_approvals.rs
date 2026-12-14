use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_publishing;

pub async fn store(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    user.authorize(GuidelinePolicy::review, ()).await?;
    guideline_publishing::approve(&revision, &user).await?;

    Ok(NoContent)
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    user.authorize(GuidelinePolicy::review, ()).await?;
    guideline_publishing::reopen(&revision, &user, None).await?;

    Ok(NoContent)
}
