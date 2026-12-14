use laravel::http::Created;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_drafts;

/// Forks a published or archived revision into a new open draft without re-running OCR.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<Created<Value>> {
    user.authorize(GuidelinePolicy::edit, ()).await?;
    let cloned = guideline_drafts::clone_from(&revision, &user).await?;

    Ok(Created(json!({ "revision": cloned })))
}
