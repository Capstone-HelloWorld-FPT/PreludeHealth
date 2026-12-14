use laravel::http::NoContent;
use laravel::prelude::*;

use crate::models::{GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_publishing;

#[laravel::input]
#[validate(authorize(GuidelinePolicy::review))]
pub struct StoreChangeRequest {
    #[validate(required, min_length(5), max_length(2000))]
    pub note: String,
}

/// Returns a submitted revision back to Prelude Studio with a mandatory reviewer note.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
    Valid(input): Valid<StoreChangeRequest>,
) -> laravel::Result<NoContent> {
    guideline_publishing::request_changes(&revision, &user, input.note).await?;

    Ok(NoContent)
}
