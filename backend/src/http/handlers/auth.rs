use laravel::hash::{self, Password};
use laravel::http::{Created, NoContent};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::rate_limit::{self, Limit};
use laravel::time::civil::Date;
use laravel::validation::{ValidRequest, invalid};
use serde::Serialize;
use serde_json::json;

use crate::models::{BiologicalSex, User};
use crate::services::{jwt, otp};

#[derive(Serialize)]
pub struct AuthUser {
    pub id: i64,
    pub first_name: String,
    pub middle_name: Option<String>,
    pub last_name: String,
    pub full_name: String,
    pub biological_sex: Option<BiologicalSex>,
    pub date_of_birth: Option<Date>,
    pub email: String,
    pub email_verified: bool,
    pub profile_completed: bool,
    pub avatar_url: Option<String>,
}

impl From<User> for AuthUser {
    fn from(user: User) -> Self {
        let full_name = user.full_name();
        let email_verified = user.email_verified_at.is_some();
        let profile_completed = user.has_completed_profile();
        let avatar_url = user.avatar_url();

        Self {
            id: user.id,
            first_name: user.first_name,
            middle_name: user.middle_name,
            last_name: user.last_name,
            full_name,
            biological_sex: user.biological_sex,
            date_of_birth: user.date_of_birth,
            email: user.email,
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
    #[validate(required, email, max_length(255), unique(User::email))]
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

    let user = create!(User {
        first_name: &input.first_name,
        middle_name: input.middle_name.as_deref(),
        last_name: &input.last_name,
        biological_sex: input.biological_sex,
        date_of_birth: input.date_of_birth,
        email: &input.email,
        password: &input.password,
    })
    .await?;

    otp::send_verification_otp(&user).await?;

    Ok(Created(json!({
        "email": user.email,
        "message": "Verification code sent to your email address.",
    }))
    .into_response())
}

pub async fn login(input: ValidRequest<LoginInput>) -> laravel::Result<Response> {
    let limit = Limit::per_minute(5);
    let key = format!("login:{}|{}", input.email, input.request().ip());

    rate_limit::check(&key, limit).await??;

    let Some(mut user) = User::first_where(User::email.eq(&input.email)).await? else {
        rate_limit::hit(&key, limit).await?;
        invalid!(email => "These credentials do not match our records.");
    };

    let Some(password_hash) = user.password.as_ref() else {
        rate_limit::hit(&key, limit).await?;
        invalid!(email => "These credentials do not match our records.");
    };

    if !hash::check(&input.password, password_hash).await {
        rate_limit::hit(&key, limit).await?;
        invalid!(email => "These credentials do not match our records.");
    }

    if hash::needs_rehash(password_hash) {
        update!(user {
            password: &input.password
        })
        .await?;
    }

    rate_limit::clear(&key).await?;

    if user.email_verified_at.is_none() {
        return Ok((
            StatusCode::FORBIDDEN,
            Json(json!({
                "code": "email_unverified",
                "email": user.email,
                "message": "Please verify your email address before signing in.",
            })),
        )
            .into_response());
    }

    let tokens = jwt::issue_tokens(&user).await?;

    Ok(jwt::attach_auth_cookies(
        Json(json!({ "user": AuthUser::from(user) })),
        &tokens,
    ))
}

pub async fn refresh(request: Request) -> laravel::Result<Response> {
    let Some(raw_token) = request.cookie(jwt::REFRESH_TOKEN_COOKIE) else {
        return Ok(jwt::clear_auth_cookies((
            StatusCode::UNAUTHORIZED,
            Json(json!({ "message": "Unauthenticated." })),
        )));
    };

    let Some((user, tokens)) = jwt::rotate_refresh_token(&raw_token).await? else {
        return Ok(jwt::clear_auth_cookies((
            StatusCode::UNAUTHORIZED,
            Json(json!({ "message": "Unauthenticated." })),
        )));
    };

    Ok(jwt::attach_auth_cookies(
        Json(json!({ "user": AuthUser::from(user) })),
        &tokens,
    ))
}

pub async fn logout(request: Request) -> laravel::Result<Response> {
    if let Some(raw_token) = request.cookie(jwt::REFRESH_TOKEN_COOKIE) {
        jwt::revoke_refresh_token(&raw_token).await?;
    }

    Ok(jwt::clear_auth_cookies(NoContent))
}

pub async fn me(Authenticated(user): Authenticated<User>) -> Json<serde_json::Value> {
    Json(json!({ "user": AuthUser::from(user) }))
}
