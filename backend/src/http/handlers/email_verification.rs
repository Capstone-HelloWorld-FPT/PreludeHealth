use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;
use serde_json::json;

use crate::http::handlers::auth::AuthUser;
use crate::models::User;
use crate::services::{jwt, otp};

#[laravel::input]
#[validate(anyone)]
pub struct VerifyEmailInput {
    #[transform(lowercase)]
    #[validate(required, email)]
    pub email: String,
    #[validate(required, min_length(6), max_length(6))]
    pub code: String,
}

#[laravel::input]
#[validate(anyone)]
pub struct ResendOtpInput {
    #[transform(lowercase)]
    #[validate(required, email)]
    pub email: String,
}

pub async fn store(Valid(input): Valid<VerifyEmailInput>) -> laravel::Result<Response> {
    let Some(mut user) = User::first_where(User::email.eq(&input.email)).await? else {
        invalid!(code => "The verification code is invalid or has expired.");
    };

    if user.email_verified_at.is_some() {
        invalid!(code => "This email address is already verified.");
    }

    if !otp::verify_otp(&user, &input.code).await? {
        invalid!(code => "The verification code is invalid or has expired.");
    }

    update!(user {
        email_verified_at: laravel::now()
    })
    .await?;
    let tokens = jwt::issue_tokens(&user).await?;

    Ok(jwt::attach_auth_cookies(
        Json(json!({ "user": AuthUser::from(user) })),
        &tokens,
    ))
}

pub async fn resend(Valid(input): Valid<ResendOtpInput>) -> laravel::Result<Json<serde_json::Value>> {
    if let Some(user) = User::first_where(User::email.eq(&input.email)).await?
        && user.email_verified_at.is_none()
    {
        otp::send_verification_otp(&user).await?;
    }

    Ok(Json(json!({
        "message": "If an unverified account exists for that email, a new verification code has been sent.",
    })))
}
