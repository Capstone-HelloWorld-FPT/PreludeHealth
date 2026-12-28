use laravel::model::update;
use laravel::prelude::*;
use laravel::time::civil::Date;
use laravel::validation::invalid;
use serde_json::json;

use crate::http::handlers::auth::AuthAccount;
use crate::models::{Account, BiologicalSex};

#[laravel::input]
#[validate(authenticated)]
pub struct ProfileInput {
    #[validate(required, max_length(100))]
    pub first_name: String,
    #[validate(max_length(100))]
    pub middle_name: Option<String>,
    #[validate(required, max_length(100))]
    pub last_name: String,
    #[validate(required)]
    pub biological_sex: BiologicalSex,
    #[validate(required)]
    pub date_of_birth: Date,
}

/// Completes the profile after sign-up and edits it later from settings.
pub async fn update(
    Authenticated(mut account): Authenticated<Account>,
    Valid(input): Valid<ProfileInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    if input.date_of_birth >= laravel::time::today() {
        invalid!(date_of_birth => "The date of birth must be in the past.");
    }

    update!(account {
        first_name: &input.first_name,
        middle_name: input.middle_name.as_deref(),
        last_name: &input.last_name,
        biological_sex: input.biological_sex,
        date_of_birth: input.date_of_birth,
    })
    .await?;

    Ok(Json(json!({ "account": AuthAccount::from(account) })))
}
