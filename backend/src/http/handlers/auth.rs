use laravel::hash::{self, Password};
use laravel::http::{Created, NoContent};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::rate_limit::{self, Limit};
use laravel::time::civil::Date;
use laravel::validation::{ValidRequest, invalid};
use serde::Serialize;
use serde_json::json;

use crate::models::{Account, BiologicalSex};
use crate::services::{jwt, otp};

#[derive(Serialize)]
pub struct AuthAccount {
    pub id: i64,
    pub first_name: String,
    pub middle_name: Option<String>,
    pub last_name: String,
    pub full_name: String,
    pub biological_sex: Option<BiologicalSex>,
    pub date_of_birth: Option<Date>,
    pub email: Option<String>,
    pub phone: Option<String>,
    pub email_verified: bool,
    pub profile_completed: bool,
    pub avatar_url: Option<String>,
}

impl From<Account> for AuthAccount {
    fn from(account: Account) -> Self {
        let full_name = account.full_name();
        let email_verified = account.email_verified_at.is_some();
        let profile_completed = account.has_completed_profile();
        let avatar_url = account.avatar_url();

        Self {
            id: account.id,
            first_name: account.first_name,
            middle_name: account.middle_name,
            last_name: account.last_name,
            full_name,
            biological_sex: account.biological_sex,
            date_of_birth: account.date_of_birth,
            email: account.email,
            phone: account.phone,
            email_verified,
            profile_completed,
            avatar_url,
        }
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct RegisterInput {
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
    #[transform(lowercase)]
    #[validate(required, email, max_length(255), unique(Account::email))]
    pub email: String,
    #[validate(required, password, confirmed)]
    pub password: Password,
}

#[laravel::input]
#[validate(anyone)]
pub struct LoginInput {
    #[transform(lowercase)]
    #[validate(required, email)]
    pub email: String,
    #[validate(required)]
    pub password: Password,
}

pub async fn register(Valid(input): Valid<RegisterInput>) -> laravel::Result<Response> {
    if input.date_of_birth >= laravel::time::today() {
        invalid!(date_of_birth => "The date of birth must be in the past.");
    }

    let account = create!(Account {
        first_name: &input.first_name,
        middle_name: input.middle_name.as_deref(),
        last_name: &input.last_name,
        biological_sex: input.biological_sex,
        date_of_birth: input.date_of_birth,
        email: &input.email,
        password: &input.password,
    })
    .await?;

    otp::send_verification_otp(&account).await?;

    Ok(Created(json!({
        "email": account.email,
        "message": "Verification code sent to your email address.",
    }))
    .into_response())
}

pub async fn login(input: ValidRequest<LoginInput>) -> laravel::Result<Response> {
    let limit = Limit::per_minute(5);
    let key = format!("login:{}|{}", input.email, input.request().ip());

    rate_limit::check(&key, limit).await??;

    let Some(mut account) = Account::first_where(Account::email.eq(&input.email)).await? else {
        rate_limit::hit(&key, limit).await?;
        invalid!(email => "These credentials do not match our records.");
    };

    // Checked before the password, so a guess during the lock never learns whether it was right.
    if account.is_locked() {
        return Ok(locked());
    }

    let Some(password_hash) = account.password.as_ref() else {
        rate_limit::hit(&key, limit).await?;
        invalid!(email => "These credentials do not match our records.");
    };

    if !hash::check(&input.password, password_hash).await {
        rate_limit::hit(&key, limit).await?;
        account.record_failed_login().await?;
        invalid!(email => "These credentials do not match our records.");
    }

    if hash::needs_rehash(password_hash) {
        update!(account {
            password: &input.password
        })
        .await?;
    }

    if account.failed_login_count > 0 {
        update!(account { failed_login_count: 0 }).await?;
    }

    rate_limit::clear(&key).await?;

    if account.is_suspended() {
        return Ok(suspended());
    }

    if account.email_verified_at.is_none() {
        return Ok((
            StatusCode::FORBIDDEN,
            Json(json!({
                "code": "email_unverified",
                "email": account.email,
                "message": "Please verify your email address before signing in.",
            })),
        )
            .into_response());
    }

    let tokens = jwt::issue_tokens(&account, Some(input.request())).await?;

    Ok(jwt::attach_auth_cookies(
        Json(json!({ "account": AuthAccount::from(account) })),
        &tokens,
    ))
}

fn locked() -> Response {
    (
        StatusCode::TOO_MANY_REQUESTS,
        Json(json!({
            "code": "account_locked",
            "message": "Too many wrong passwords. Please try again in a few minutes.",
        })),
    )
        .into_response()
}

/// Only for someone who has proved the account is theirs, so it doesn't reveal which ones exist.
pub fn suspended() -> Response {
    (
        StatusCode::FORBIDDEN,
        Json(json!({
            "code": "account_suspended",
            "message": "This account has been suspended.",
        })),
    )
        .into_response()
}

pub async fn refresh(request: Request) -> laravel::Result<Response> {
    let Some(raw_token) = request.cookie(jwt::REFRESH_TOKEN_COOKIE) else {
        return Ok(jwt::clear_auth_cookies((
            StatusCode::UNAUTHORIZED,
            Json(json!({ "message": "Unauthenticated." })),
        )));
    };

    let Some((account, tokens)) = jwt::rotate_refresh_token(&raw_token, &request).await? else {
        return Ok(jwt::clear_auth_cookies((
            StatusCode::UNAUTHORIZED,
            Json(json!({ "message": "Unauthenticated." })),
        )));
    };

    Ok(jwt::attach_auth_cookies(
        Json(json!({ "account": AuthAccount::from(account) })),
        &tokens,
    ))
}

/// Signs in: creates the caller's session, `/api/auth/session`.
pub async fn store_session(input: ValidRequest<LoginInput>) -> laravel::Result<Response> {
    Ok(created(login(input).await?))
}

/// Swaps the refresh cookie for new tokens. A `POST`, because each token works once.
pub async fn store_session_tokens(request: Request) -> laravel::Result<Response> {
    Ok(created(refresh(request).await?))
}

fn created(mut response: Response) -> Response {
    if response.status() == StatusCode::OK {
        *response.status_mut() = StatusCode::CREATED;
    }

    response
}

/// Signs out: deletes the caller's session.
pub async fn logout(request: Request) -> laravel::Result<Response> {
    if let Some(raw_token) = request.cookie(jwt::REFRESH_TOKEN_COOKIE) {
        jwt::revoke_refresh_token(&raw_token).await?;
    }

    Ok(jwt::clear_auth_cookies(NoContent))
}

pub async fn me(Authenticated(account): Authenticated<Account>) -> Json<serde_json::Value> {
    Json(json!({ "account": AuthAccount::from(account) }))
}
