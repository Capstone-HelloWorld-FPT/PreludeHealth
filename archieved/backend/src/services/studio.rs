//! Signs Prelude Studio in through the browser (the authorization code flow for native apps, RFC
//! 8252): the signed-in user approves at `/studio/authorize`, the browser hands a one-time code to
//! the Studio on 127.0.0.1, and the Studio trades it, with the PKCE verifier only it knows, for tokens.

use laravel::cache;
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

use crate::models::Account;
use crate::services::{jwt, pkce};

const AUTHORIZE_PAGE: &str = "/studio/authorize?";
const MAX_PATH_LENGTH: usize = 512;

#[derive(Serialize, Deserialize)]
struct PendingAuthorization {
    user_id: i64,
    code_challenge: String,
}

/// Issues the one-time code for `user`. Short-lived: the Studio is already waiting for it.
pub async fn authorize(account: &Account, code_challenge: String) -> laravel::Result<String> {
    let code = pkce::random_token();
    let pending = PendingAuthorization {
        user_id: account.id,
        code_challenge,
    };
    cache::put(&cache_key(&code), &pending, 1.minutes()).await?;

    Ok(code)
}

/// Spends the code, even when the verifier is wrong, so that it can't be guessed at.
pub async fn redeem(code: &str, code_verifier: &str) -> laravel::Result<Option<Account>> {
    let Some(pending) = cache::pull::<PendingAuthorization>(&cache_key(code)).await? else {
        return Ok(None);
    };
    if pkce::challenge(code_verifier) != pending.code_challenge {
        return Ok(None);
    }

    Account::find(pending.user_id).await
}

/// The only page sign-in may return to besides the usual ones, so that a crafted link can't send a
/// freshly signed-in user elsewhere.
pub fn is_authorize_path(path: &str) -> bool {
    path.len() <= MAX_PATH_LENGTH
        && path.starts_with(AUTHORIZE_PAGE)
        && path.bytes().all(|byte| byte.is_ascii_graphic() && byte != b'\\')
}

fn cache_key(code: &str) -> String {
    format!("studio:authorization:{}", jwt::sha256_hex(code))
}
