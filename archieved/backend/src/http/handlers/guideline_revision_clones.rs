use laravel::http::Created;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Account, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_drafts;

/// Forks a published or archived revision into a new open draft without re-running OCR.
pub async fn store(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<Created<Value>> {
    account.authorize(GuidelinePolicy::edit, ()).await?;
    let cloned = guideline_drafts::clone_from(&revision, &account).await?;

    Ok(Created(json!({ "revision": cloned })))
}
