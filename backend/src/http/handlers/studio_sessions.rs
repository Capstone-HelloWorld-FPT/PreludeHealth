//! The Studio's tokens, in JSON rather than the cookies browsers get. Refresh tokens rotate the same
//! way: using one twice ends the session.

use laravel::http::NoContent;
use laravel::prelude::*;
use serde::Serialize;
use serde_json::json;

use super::auth::AuthUser;
use crate::config::auth::AuthConfig;
use crate::models::User;
use crate::services::{jwt, studio};

#[laravel::input]
#[validate(anyone)]
pub struct StoreStudioSession {
    #[validate(required, max_length(128))]
    pub code: String,
    #[validate(required, min_length(43), max_length(128))]
    pub code_verifier: String,
}

#[laravel::input]
#[validate(anyone)]
pub struct StudioRefreshToken {
    #[validate(required, max_length(128))]
    pub refresh_token: String,
}

#[derive(Serialize)]
struct StudioSession {
    user: AuthUser,
    access_token: String,
    /// In seconds.
    expires_in: i64,
    refresh_token: String,
}

pub async fn store(Valid(input): Valid<StoreStudioSession>) -> laravel::Result<Response> {
    let Some(user) = studio::redeem(&input.code, &input.code_verifier).await? else {
        return Ok(unauthenticated());
    };
    let tokens = jwt::issue_tokens(&user).await?;

    Ok(session(user, tokens))
}

pub async fn refresh(Valid(input): Valid<StudioRefreshToken>) -> laravel::Result<Response> {
    Ok(match jwt::rotate_refresh_token(&input.refresh_token).await? {
        Some((user, tokens)) => session(user, tokens),
        None => unauthenticated(),
    })
}

pub async fn logout(Valid(input): Valid<StudioRefreshToken>) -> laravel::Result<NoContent> {
    jwt::revoke_refresh_token(&input.refresh_token).await?;

    Ok(NoContent)
}

fn session(user: User, tokens: jwt::TokenPair) -> Response {
    let config = laravel::config();

    Json(StudioSession {
        user: AuthUser::from(user),
        access_token: tokens.access_token,
        expires_in: config.section::<AuthConfig>().access_ttl_minutes * 60,
        refresh_token: tokens.refresh_token,
    })
    .into_response()
}

fn unauthenticated() -> Response {
    (StatusCode::UNAUTHORIZED, Json(json!({ "message": "Unauthenticated." }))).into_response()
}
