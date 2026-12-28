use laravel::http::Created;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Account, GuidelinePolicy};
use crate::services::studio;

#[laravel::input]
#[validate(authorize(GuidelinePolicy::view_any))]
pub struct StoreStudioAuthorization {
    /// The base64url SHA-256 of the Studio's verifier.
    #[validate(required, regex(r"\A[A-Za-z0-9_-]{43}\z"))]
    pub code_challenge: String,
}

/// The user approved the Studio in the browser: a code for the Studio to trade for tokens.
pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<StoreStudioAuthorization>,
) -> laravel::Result<Created<Value>> {
    let code = studio::authorize(&account, input.code_challenge).await?;

    Ok(Created(json!({ "code": code })))
}
