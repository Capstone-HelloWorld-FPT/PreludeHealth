use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::{ValidRequest, invalid};
use serde_json::json;

use crate::http::handlers::auth::{self, AuthAccount};
use crate::models::Account;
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

pub async fn store(input: ValidRequest<VerifyEmailInput>) -> laravel::Result<Response> {
    let Some(mut account) = Account::first_where(Account::email.eq(&input.email)).await? else {
        invalid!(code => "The verification code is invalid or has expired.");
    };

    if account.email_verified_at.is_some() {
        invalid!(code => "This email address is already verified.");
    }

    if !otp::verify_otp(&account, &input.code).await? {
        invalid!(code => "The verification code is invalid or has expired.");
    }

    update!(account {
        email_verified_at: laravel::now()
    })
    .await?;

    if account.is_suspended() {
        return Ok(auth::suspended());
    }

    let tokens = jwt::issue_tokens(&account, Some(input.request())).await?;

    Ok(jwt::attach_auth_cookies(
        Json(json!({ "account": AuthAccount::from(account) })),
        &tokens,
    ))
}

pub async fn resend(Valid(input): Valid<ResendOtpInput>) -> laravel::Result<Json<serde_json::Value>> {
    if let Some(account) = Account::first_where(Account::email.eq(&input.email)).await?
        && account.email_verified_at.is_none()
    {
        otp::send_verification_otp(&account).await?;
    }

    Ok(Json(json!({
        "message": "If an unverified account exists for that email, a new verification code has been sent.",
    })))
}
