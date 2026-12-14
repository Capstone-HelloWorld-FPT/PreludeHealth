use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_publishing;

/// Publishing goes on in the background; `GET /guidelines/{guideline}` tells how far it is.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<StatusCode> {
    user.authorize(GuidelinePolicy::publish, ()).await?;
    guideline_publishing::request(&revision, &user).await?;

    Ok(StatusCode::ACCEPTED)
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    user.authorize(GuidelinePolicy::archive, ()).await?;
    guideline_publishing::archive(&revision).await?;

    Ok(NoContent)
}
