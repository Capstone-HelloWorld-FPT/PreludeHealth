use laravel::auth::social::Provider;
use laravel::cache;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

use crate::config::auth::GoogleOAuthConfig;
use crate::models::Account;
use crate::services::{jwt, pkce, studio};

const GOOGLE_AUTH_URL: &str = "https://accounts.google.com/o/oauth2/v2/auth";
const GOOGLE_TOKEN_URL: &str = "https://oauth2.googleapis.com/token";
const GOOGLE_USERINFO_URL: &str = "https://openidconnect.googleapis.com/v1/userinfo";

#[laravel::query]
pub struct GoogleRedirectQuery {
    pub return_to: Option<String>,
}

/// What the callback needs back from the redirect that started the sign-in.
#[derive(Serialize, Deserialize)]
struct PendingSignIn {
    code_verifier: String,
    return_to: Option<String>,
}

#[laravel::query]
pub struct GoogleCallbackQuery {
    pub code: Option<String>,
    pub state: Option<String>,
    pub error: Option<String>,
}

#[derive(Deserialize)]
struct GoogleTokenResponse {
    access_token: String,
}

#[derive(Deserialize)]
struct GoogleUserInfo {
    sub: String,
    email: Option<String>,
    #[serde(default)]
    email_verified: bool,
    name: Option<String>,
    given_name: Option<String>,
    family_name: Option<String>,
}

pub async fn redirect(Query(query): Query<GoogleRedirectQuery>) -> laravel::Result<Redirect> {
    let config = laravel::config();
    let google = config.section::<GoogleOAuthConfig>();
    if !google.is_configured() {
        return Err(laravel::abort(404));
    }

    let state = pkce::random_token();
    let code_verifier = pkce::random_token();
    let code_challenge = pkce::challenge(&code_verifier);
    let redirect_uri = google.resolved_redirect_uri(&config.app.url);

    let pending = PendingSignIn {
        code_verifier,
        return_to: query.return_to.filter(|path| studio::is_authorize_path(path)),
    };
    cache::put(&state_cache_key(&state), &pending, 10.minutes()).await?;

    let query = [
        ("client_id", google.client_id.as_str()),
        ("redirect_uri", redirect_uri.as_str()),
        ("response_type", "code"),
        ("scope", "openid email profile"),
        ("state", state.as_str()),
        ("code_challenge", code_challenge.as_str()),
        ("code_challenge_method", "S256"),
        ("prompt", "select_account"),
    ];

    let encoded = query
        .iter()
        .map(|(k, v)| format!("{k}={}", percent_encode(v)))
        .collect::<Vec<_>>()
        .join("&");

    Ok(Redirect::to(format!("{GOOGLE_AUTH_URL}?{encoded}")))
}

pub async fn callback(Query(query): Query<GoogleCallbackQuery>, request: Request) -> laravel::Result<Response> {
    if query.error.is_some() {
        return Ok(Redirect::to("/login?error=oauth_denied").into_response());
    }

    let (Some(code), Some(state)) = (query.code, query.state) else {
        return Ok(Redirect::to("/login?error=oauth_invalid_state").into_response());
    };

    let Some(pending) = cache::pull::<PendingSignIn>(&state_cache_key(&state)).await? else {
        return Ok(Redirect::to("/login?error=oauth_invalid_state").into_response());
    };

    let config = laravel::config();
    let google = config.section::<GoogleOAuthConfig>();
    if !google.is_configured() {
        return Err(laravel::abort(404));
    }

    let redirect_uri = google.resolved_redirect_uri(&config.app.url);

    let token_response = client::post(GOOGLE_TOKEN_URL)
        .form([
            ("code", code.as_str()),
            ("client_id", google.client_id.as_str()),
            ("client_secret", google.client_secret.as_str()),
            ("redirect_uri", redirect_uri.as_str()),
            ("grant_type", "authorization_code"),
            ("code_verifier", pending.code_verifier.as_str()),
        ])
        .await?;

    if !token_response.successful() {
        return Ok(Redirect::to("/login?error=oauth_failed").into_response());
    }

    let token: GoogleTokenResponse = token_response.json()?;

    let profile_response = client::get(GOOGLE_USERINFO_URL).token(&token.access_token).await?;

    if !profile_response.successful() {
        return Ok(Redirect::to("/login?error=oauth_failed").into_response());
    }

    let profile: GoogleUserInfo = profile_response.json()?;

    let Some(account) = find_or_create_account(&profile).await? else {
        return Ok(Redirect::to("/login?error=oauth_unverified_email").into_response());
    };

    if account.is_suspended() {
        return Ok(Redirect::to("/login?error=account_suspended").into_response());
    }

    let tokens = jwt::issue_tokens(&account, Some(&request)).await?;
    let target = if account.has_completed_profile() {
        pending.return_to.unwrap_or_else(|| "/home".to_owned())
    } else {
        "/complete-profile".to_owned()
    };

    Ok(jwt::attach_auth_cookies(Redirect::to(target), &tokens))
}

async fn find_or_create_account(profile: &GoogleUserInfo) -> laravel::Result<Option<Account>> {
    let provider = Provider::GOOGLE;
    let linked = Account::first_where(Account::provider.eq(&provider) & Account::provider_id.eq(&profile.sub)).await?;

    if linked.is_some() {
        return Ok(linked);
    }

    if !profile.email_verified {
        return Ok(None);
    }

    let Some(email) = profile.email.as_deref() else {
        return Ok(None);
    };

    let normalized_email = email.to_lowercase();

    if let Some(mut account) = Account::first_where(Account::email.eq(&normalized_email)).await? {
        if account.email_verified_at.is_none() {
            update!(account {
                password: None,
                email_verified_at: laravel::now(),
            })
            .await?;
        }

        if account.provider.is_none() {
            update!(account {
                provider: &provider,
                provider_id: &profile.sub,
            })
            .await?;
        }

        return Ok(Some(account));
    }

    let (first_name, last_name) = extract_names(profile, &normalized_email);

    let account = create!(Account {
        first_name,
        last_name,
        email: normalized_email,
        email_verified_at: laravel::now(),
        provider: &provider,
        provider_id: &profile.sub,
    })
    .await?;

    Ok(Some(account))
}

fn extract_names(profile: &GoogleUserInfo, email: &str) -> (String, String) {
    let given = profile.given_name.as_deref().map(str::trim).filter(|s| !s.is_empty());
    let family = profile.family_name.as_deref().map(str::trim).filter(|s| !s.is_empty());

    if let Some(first) = given {
        return (first.to_owned(), family.unwrap_or("").to_owned());
    }

    if let Some(full) = profile.name.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
        let mut parts = full.split_whitespace();
        let first = parts.next().unwrap_or(full).to_owned();
        let rest: Vec<&str> = parts.collect();
        return (first, rest.join(" "));
    }

    let fallback = email.split('@').next().unwrap_or("User").to_owned();
    (fallback, String::new())
}

fn state_cache_key(state: &str) -> String {
    format!("oauth:google:{state}")
}

fn percent_encode(input: &str) -> String {
    use std::fmt::Write as _;

    let mut out = String::with_capacity(input.len());
    for byte in input.bytes() {
        match byte {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'_' | b'.' | b'~' => {
                out.push(byte as char);
            }
            _ => {
                let _ = write!(out, "%{byte:02X}");
            }
        }
    }
    out
}
