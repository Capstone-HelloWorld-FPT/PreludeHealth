//! The Studio's tokens, in JSON rather than the cookies browsers get. Refresh tokens rotate the same
//! way: using one twice ends the session.

use laravel::http::NoContent;
use laravel::prelude::*;
use laravel::validation::ValidRequest;
use serde::Serialize;
use serde_json::json;

use super::auth::AuthAccount;
use crate::config::auth::AuthConfig;
use crate::models::Account;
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
    user: AuthAccount,
    access_token: String,
    /// In seconds.
    expires_in: i64,
    refresh_token: String,
}

pub async fn store(input: ValidRequest<StoreStudioSession>) -> laravel::Result<Response> {
    let Some(account) = studio::redeem(&input.code, &input.code_verifier).await? else {
        return Ok(unauthenticated());
    };
    let tokens = jwt::issue_tokens(&account, Some(input.request())).await?;

    Ok(session(account, tokens))
}

pub async fn refresh(input: ValidRequest<StudioRefreshToken>) -> laravel::Result<Response> {
    Ok(
        match jwt::rotate_refresh_token(&input.refresh_token, input.request()).await? {
            Some((account, tokens)) => session(account, tokens),
            None => unauthenticated(),
        },
    )
}

pub async fn logout(Valid(input): Valid<StudioRefreshToken>) -> laravel::Result<NoContent> {
    jwt::revoke_refresh_token(&input.refresh_token).await?;

    Ok(NoContent)
}

fn session(account: Account, tokens: jwt::TokenPair) -> Response {
    let config = laravel::config();

    Json(StudioSession {
        user: AuthAccount::from(account),
        access_token: tokens.access_token,
        expires_in: config.section::<AuthConfig>().access_ttl_minutes * 60,
        refresh_token: tokens.refresh_token,
    })
    .into_response()
}

fn unauthenticated() -> Response {
    (StatusCode::UNAUTHORIZED, Json(json!({ "message": "Unauthenticated." }))).into_response()
}
