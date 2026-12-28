use jsonwebtoken::{Algorithm, DecodingKey, EncodingKey, Header, Validation, decode, encode};
use laravel::cookie::{Cookie, SameSite};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use rand::RngExt;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

use crate::config::auth::AuthConfig;
use crate::models::{Account, Area, RefreshToken};

pub const ACCESS_TOKEN_COOKIE: &str = "prelude_access_token";
pub const REFRESH_TOKEN_COOKIE: &str = "prelude_refresh_token";

#[derive(Debug, Clone)]
pub struct TokenPair {
    pub access_token: String,
    pub refresh_token: String,
}

#[derive(Debug, Serialize, Deserialize)]
struct Claims {
    sub: i64,
    /// Tokens issued before areas existed have none.
    #[serde(default)]
    area: Area,
    iat: i64,
    exp: i64,
}

/// Starts a session, at work until BE-09 lets people switch: without a job, that area grants nothing.
/// `request` tells which device it belongs to; there is none outside HTTP.
pub async fn issue_tokens(account: &Account, request: Option<&Request>) -> laravel::Result<TokenPair> {
    let (tokens, _) = issue_tokens_for_family(account, str::uuid7(), Area::Work, request).await?;

    Ok(tokens)
}

/// The account a valid token belongs to, and the area its session is in.
pub fn verify_access_token(token: &str) -> Option<(i64, Area)> {
    let secret = jwt_secret()?;
    let mut validation = Validation::new(Algorithm::HS256);
    validation.validate_exp = false;

    let key = DecodingKey::from_secret(secret.as_bytes()).ok()?;
    let data = decode::<Claims>(token, &key, &validation).ok()?;

    let now = laravel::now().timestamp().as_second();
    if data.claims.exp <= now {
        return None;
    }

    Some((data.claims.sub, data.claims.area))
}

pub async fn rotate_refresh_token(raw_token: &str, request: &Request) -> laravel::Result<Option<(Account, TokenPair)>> {
    let hash = sha256_hex(raw_token);
    let Some(mut record) = RefreshToken::first_where(RefreshToken::token_hash.eq(&hash)).await? else {
        return Ok(None);
    };

    if record.revoked_at.is_some() {
        revoke_family(record.family_id).await?;
        return Ok(None);
    }

    if record.expires_at <= laravel::now().timestamp() {
        return Ok(None);
    }

    let Some(account) = Account::find(record.account_id).await? else {
        return Ok(None);
    };
    if account.is_suspended() {
        revoke_family(record.family_id).await?;
        return Ok(None);
    }

    let (pair, replacement) = issue_tokens_for_family(&account, record.family_id, record.area, Some(request)).await?;
    update!(record {
        revoked_at: laravel::now(),
        replaced_by_id: Some(replacement.id),
    })
    .await?;

    Ok(Some((account, pair)))
}

pub async fn revoke_refresh_token(raw_token: &str) -> laravel::Result<()> {
    let hash = sha256_hex(raw_token);
    if let Some(mut record) = RefreshToken::first_where(RefreshToken::token_hash.eq(&hash)).await?
        && record.revoked_at.is_none()
    {
        update!(record {
            revoked_at: laravel::now()
        })
        .await?;
    }

    Ok(())
}

pub fn attach_auth_cookies<R: IntoResponse>(response: R, tokens: &TokenPair) -> Response {
    let config = laravel::config();
    let auth = config.section::<AuthConfig>();
    let secure = config.app.env.is_production();

    let access_cookie = Cookie::new(ACCESS_TOKEN_COOKIE, tokens.access_token.clone())
        .path("/")
        .http_only(true)
        .same_site(SameSite::Lax)
        .secure(secure)
        .max_age(auth.access_ttl_minutes.minutes());

    let refresh_cookie = Cookie::new(REFRESH_TOKEN_COOKIE, tokens.refresh_token.clone())
        .path("/")
        .http_only(true)
        .same_site(SameSite::Lax)
        .secure(secure)
        .max_age(auth.refresh_ttl_days.days());

    response
        .into_response()
        .with_cookie(access_cookie)
        .with_cookie(refresh_cookie)
}

pub fn clear_auth_cookies<R: IntoResponse>(response: R) -> Response {
    response
        .into_response()
        .without_cookie(Cookie::new(ACCESS_TOKEN_COOKIE, "").path("/"))
        .without_cookie(Cookie::new(REFRESH_TOKEN_COOKIE, "").path("/"))
}

pub fn sha256_hex(input: &str) -> String {
    hex::encode(Sha256::digest(input.as_bytes()))
}

async fn issue_tokens_for_family(
    account: &Account,
    family_id: Uuid,
    area: Area,
    request: Option<&Request>,
) -> laravel::Result<(TokenPair, RefreshToken)> {
    // A client picks its own user agent, so cut it to what the column holds...
    let user_agent: Option<String> = request
        .and_then(|request| request.header("user-agent"))
        .map(|agent| agent.chars().take(255).collect());
    let ip_address = request.map(Request::ip);

    let config = laravel::config();
    let auth = config.section::<AuthConfig>();
    let now = laravel::now();
    let access_exp = now.plus(auth.access_ttl_minutes.minutes());
    let refresh_exp = now.plus(auth.refresh_ttl_days.days());

    let claims = Claims {
        sub: account.id,
        area,
        iat: now.timestamp().as_second(),
        exp: access_exp.timestamp().as_second(),
    };

    let secret =
        jwt_secret().ok_or_else(|| std::io::Error::other("JWT_SECRET must be configured before issuing tokens"))?;

    let encoding_key =
        EncodingKey::from_secret(secret.as_bytes()).map_err(|error| std::io::Error::other(error.to_string()))?;

    let access_token = encode(&Header::new(Algorithm::HS256), &claims, &encoding_key)
        .map_err(|error| std::io::Error::other(error.to_string()))?;

    let refresh_token = generate_opaque_token();
    let token_hash = sha256_hex(&refresh_token);

    let record = create!(RefreshToken {
        account_id: account.id,
        family_id,
        area,
        token_hash,
        expires_at: refresh_exp.timestamp(),
        user_agent,
        ip_address,
        last_active_at: now.timestamp(),
    })
    .await?;

    Ok((
        TokenPair {
            access_token,
            refresh_token,
        },
        record,
    ))
}

async fn revoke_family(family_id: Uuid) -> laravel::Result<()> {
    let tokens = RefreshToken::query()
        .filter(RefreshToken::family_id.eq(family_id) & RefreshToken::revoked_at.is_null())
        .get()
        .await?;

    let now = laravel::now().timestamp();
    for mut token in tokens {
        update!(token { revoked_at: now }).await?;
    }

    Ok(())
}

fn generate_opaque_token() -> String {
    let mut bytes = [0u8; 32];
    rand::rng().fill(&mut bytes);
    hex::encode(bytes)
}

fn jwt_secret() -> Option<String> {
    let config = laravel::config();
    let auth = config.section::<AuthConfig>();
    if !auth.jwt_secret.is_empty() {
        return Some(auth.jwt_secret.clone());
    }

    None
}
