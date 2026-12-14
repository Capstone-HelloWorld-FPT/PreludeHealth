use laravel::prelude::*;

use crate::models::{GuidelinePolicy, User};
use crate::services::guideline_answers::{self, Answer};

#[laravel::input]
#[validate(authorize(GuidelinePolicy::ask))]
pub struct StoreQuestion {
    #[validate(required, max_length(1000))]
    pub question: String,
}

/// Nothing is stored: a question may describe a patient.
pub async fn store(
    Authenticated(_): Authenticated<User>,
    Valid(input): Valid<StoreQuestion>,
) -> laravel::Result<Json<Answer>> {
    Ok(Json(guideline_answers::answer(&input.question).await?))
}
