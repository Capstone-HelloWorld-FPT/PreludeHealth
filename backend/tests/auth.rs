use app::mail::VerificationOtpEmail;
use app::models::{Account, BiologicalSex};
use app::services::jwt::{ACCESS_TOKEN_COOKIE, REFRESH_TOKEN_COOKIE};
use laravel::http::client;
use laravel::mail;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::prelude::*;

#[laravel::test]
async fn accounts_can_register_verify_email_with_otp_and_access_me(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();

    let register = app
        .post("/api/auth/register")
        .json(json!({
            "first_name": "Jane",
            "middle_name": "Marie",
            "last_name": "Doe",
            "biological_sex": "female",
            "date_of_birth": "1994-05-12",
            "email": "Jane.Doe@example.com",
            "password": "Password123!",
            "password_confirmation": "Password123!",
        }))
        .await;

    register.assert_created();

    app.assert_database_has(
        "accounts",
        json!({
            "first_name": "Jane",
            "middle_name": "Marie",
            "last_name": "Doe",
            "biological_sex": "female",
            "email": "jane.doe@example.com",
        }),
    )
    .await;

    let emails = mail.queued::<VerificationOtpEmail>();
    assert_eq!(emails.len(), 1);
    let code = emails[0].mailable().code.clone();
    assert_eq!(code.len(), 6);

    // Unverified accounts cannot sign in yet.
    app.post("/api/auth/login")
        .json(json!({
            "email": "jane.doe@example.com",
            "password": "Password123!",
        }))
        .await
        .assert_forbidden();

    // Verify with OTP issues JWT + refresh cookies.
    let verified = app
        .post("/api/auth/verify-email")
        .json(json!({
            "email": "jane.doe@example.com",
            "code": code,
        }))
        .await;

    verified
        .assert_ok()
        .assert_cookie_present(ACCESS_TOKEN_COOKIE)
        .assert_cookie_present(REFRESH_TOKEN_COOKIE);

    app.get("/api/auth/me")
        .with_cookies_from(&verified)
        .await
        .assert_ok()
        .assert_json_path("account.email", "jane.doe@example.com")
        .assert_json_path("account.full_name", "Jane Marie Doe")
        .assert_json_path("account.profile_completed", true);

    Ok(())
}

#[laravel::test]
async fn invalid_or_expired_otp_is_rejected_and_can_be_resent(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let account = Account::factory().unverified().create().await?;

    app.post("/api/auth/verify-email/resend")
        .json(json!({ "email": account.email }))
        .await
        .assert_ok();

    let emails = mail.queued::<VerificationOtpEmail>();
    assert_eq!(emails.len(), 1);
    let first_code = emails[0].mailable().code.clone();

    app.post("/api/auth/verify-email")
        .json(json!({
            "email": account.email,
            "code": "000000",
        }))
        .await
        .assert_unprocessable();

    // Expire the OTP by traveling past TTL.
    app.travel(15.minutes());

    app.post("/api/auth/verify-email")
        .json(json!({
            "email": account.email,
            "code": first_code,
        }))
        .await
        .assert_unprocessable();

    // Resend a fresh OTP and verify it succeeds.
    app.post("/api/auth/verify-email/resend")
        .json(json!({ "email": account.email }))
        .await
        .assert_ok();

    let emails = mail.queued::<VerificationOtpEmail>();
    assert_eq!(emails.len(), 2);
    let fresh_code = emails[1].mailable().code.clone();

    app.post("/api/auth/verify-email")
        .json(json!({
            "email": account.email,
            "code": fresh_code,
        }))
        .await
        .assert_ok();

    Ok(())
}

#[laravel::test]
async fn login_refresh_rotation_reuse_detection_and_logout(app: Application) -> laravel::Result<()> {
    let account = create!(Account::factory() {
        email: "alice@example.com",
        password: "Password123!",
    })
    .await?;

    app.get("/api/auth/me").await.assert_unauthorized();

    app.post("/api/auth/login")
        .json(json!({
            "email": "alice@example.com",
            "password": "wrong-password",
        }))
        .await
        .assert_unprocessable();

    let login = app
        .post("/api/auth/login")
        .json(json!({
            "email": "alice@example.com",
            "password": "Password123!",
        }))
        .await;

    login
        .assert_ok()
        .assert_cookie_present(ACCESS_TOKEN_COOKIE)
        .assert_cookie_present(REFRESH_TOKEN_COOKIE);

    // Expire access token, confirm /me fails, then refresh.
    app.travel(20.minutes());

    app.get("/api/auth/me")
        .with_cookies_from(&login)
        .await
        .assert_unauthorized();

    let refreshed = app.post("/api/auth/refresh").with_cookies_from(&login).await;

    refreshed
        .assert_ok()
        .assert_cookie_present(ACCESS_TOKEN_COOKIE)
        .assert_cookie_present(REFRESH_TOKEN_COOKIE);

    app.get("/api/auth/me")
        .with_cookies_from(&refreshed)
        .await
        .assert_ok()
        .assert_json_path("account.id", account.id);

    // Reusing the already-rotated refresh token fails and revokes the family.
    app.post("/api/auth/refresh")
        .with_cookies_from(&login)
        .await
        .assert_unauthorized();

    app.post("/api/auth/refresh")
        .with_cookies_from(&refreshed)
        .await
        .assert_unauthorized();

    // Fresh login + logout clears cookies and revokes refresh token.
    let login2 = app
        .post("/api/auth/login")
        .json(json!({
            "email": "alice@example.com",
            "password": "Password123!",
        }))
        .await;
    login2.assert_ok();

    let logout = app.post("/api/auth/logout").with_cookies_from(&login2).await;

    logout
        .assert_no_content()
        .assert_cookie_expired(ACCESS_TOKEN_COOKIE)
        .assert_cookie_expired(REFRESH_TOKEN_COOKIE);

    app.post("/api/auth/refresh")
        .with_cookies_from(&login2)
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn google_oauth_redirects_new_accounts_to_complete_profile(app: Application) -> laravel::Result<()> {
    let _http = client::fake()
        .with(
            "oauth2.googleapis.com/token",
            json!({ "access_token": "google-access-token" }),
        )
        .with(
            "openidconnect.googleapis.com/v1/userinfo",
            json!({
                "sub": "google-sub-123",
                "name": "Alex Nguyen",
                "given_name": "Alex",
                "family_name": "Nguyen",
                "email": "alex@example.com",
                "email_verified": true,
            }),
        );

    let redirect = app.get("/api/auth/google/redirect").await;
    redirect.assert_redirect().assert_cookie_missing("laravel_session");

    let location = redirect
        .header("location")
        .expect("redirect location header should exist");
    let state = extract_query_param(location, "state").expect("state param should exist");

    let callback = app
        .get(format!("/api/auth/google/callback?code=auth-code&state={state}"))
        .await;
    callback
        .assert_redirect_to("/complete-profile")
        .assert_cookie_present(ACCESS_TOKEN_COOKIE)
        .assert_cookie_present(REFRESH_TOKEN_COOKIE)
        .assert_cookie_missing("laravel_session");

    app.get("/api/auth/me")
        .with_cookies_from(&callback)
        .await
        .assert_ok()
        .assert_json_path("account.email", "alex@example.com")
        .assert_json_path("account.profile_completed", false);

    // Complete profile.
    app.post("/api/auth/complete-profile")
        .with_cookies_from(&callback)
        .json(json!({
            "first_name": "Alex",
            "middle_name": "Van",
            "last_name": "Nguyen",
            "biological_sex": "male",
            "date_of_birth": "1992-03-10",
        }))
        .await
        .assert_ok()
        .assert_json_path("account.profile_completed", true)
        .assert_json_path("account.full_name", "Alex Van Nguyen");

    // Returning Google account with completed profile goes straight to /home.
    let redirect2 = app.get("/api/auth/google/redirect").await;
    let state2 = extract_query_param(redirect2.header("location").expect("location"), "state").expect("state");

    app.get(format!("/api/auth/google/callback?code=auth-code&state={state2}"))
        .await
        .assert_redirect_to("/home");

    let account = Account::first_where(Account::email.eq("alex@example.com"))
        .await?
        .expect("account should exist");
    assert_eq!(account.biological_sex, Some(BiologicalSex::Male));

    Ok(())
}

#[laravel::test]
async fn google_oauth_cancellation_and_invalid_state_redirect_to_login(app: Application) -> laravel::Result<()> {
    app.get("/api/auth/google/callback?error=access_denied")
        .await
        .assert_redirect_to("/login?error=oauth_denied");

    app.get("/api/auth/google/callback?code=auth-code&state=invalid-state")
        .await
        .assert_redirect_to("/login?error=oauth_invalid_state");

    Ok(())
}

fn extract_query_param(url: &str, key: &str) -> Option<String> {
    let query = url.split_once('?')?.1;
    for pair in query.split('&') {
        let (k, v) = pair.split_once('=')?;
        if k == key {
            return Some(v.to_owned());
        }
    }
    None
}
