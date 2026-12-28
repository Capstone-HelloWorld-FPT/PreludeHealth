use app::models::{Account, PermissionNode, SubjectType};
use app::services::jwt;
use app::services::permissions::NodePattern;
use laravel::http::client;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::prelude::*;
use serde_json::Value;

// The example pair from RFC 7636, appendix B.
const VERIFIER: &str = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk";
const CHALLENGE: &str = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";

async fn editor() -> laravel::Result<(Account, String)> {
    let account = Account::factory().create().await?;
    create!(PermissionNode {
        subject_type: SubjectType::Account,
        subject_id: account.id,
        node: NodePattern::new("guidelines.view"),
        allowed: true,
    })
    .await?;
    let token = jwt::issue_tokens(&account, None).await?.access_token;
    Ok((account, token))
}

async fn authorize(app: &Application, token: &str) -> Value {
    let response = app
        .post("/api/auth/studio/authorizations")
        .token(token)
        .json(json!({ "code_challenge": CHALLENGE }))
        .await;
    response.assert_created();
    response.json()["code"].clone()
}

#[laravel::test]
async fn the_studio_trades_an_approved_code_for_tokens_once(app: Application) -> laravel::Result<()> {
    let (account, token) = editor().await?;
    let code = authorize(&app, &token).await;
    let trade = json!({ "code": code, "code_verifier": VERIFIER });

    let session = app.post("/api/auth/studio/session").json(trade.clone()).await;
    session.assert_ok().assert_json_path("user.id", account.id);
    let session = session.json();

    app.get("/api/auth/me")
        .token(session["access_token"].as_str().expect("an access token"))
        .await
        .assert_ok()
        .assert_json_path("account.id", account.id);

    app.post("/api/auth/studio/session")
        .json(trade)
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn a_wrong_verifier_spends_the_code_and_codes_expire(app: Application) -> laravel::Result<()> {
    let (_, token) = editor().await?;

    let code = authorize(&app, &token).await;
    for verifier in ["x".repeat(43), VERIFIER.to_owned()] {
        app.post("/api/auth/studio/session")
            .json(json!({ "code": code, "code_verifier": verifier }))
            .await
            .assert_unauthorized();
    }

    let code = authorize(&app, &token).await;
    app.travel(2.minutes());
    app.post("/api/auth/studio/session")
        .json(json!({ "code": code, "code_verifier": VERIFIER }))
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn only_accounts_that_may_view_guidelines_can_authorize_the_studio(app: Application) -> laravel::Result<()> {
    let input = json!({ "code_challenge": CHALLENGE });
    app.post("/api/auth/studio/authorizations")
        .json(input.clone())
        .await
        .assert_unauthorized();

    let patient = Account::factory().create().await?;
    let token = jwt::issue_tokens(&patient, None).await?.access_token;
    app.post("/api/auth/studio/authorizations")
        .token(&token)
        .json(input)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn studio_refresh_tokens_rotate_and_reuse_or_logout_ends_the_session(app: Application) -> laravel::Result<()> {
    let account = Account::factory().create().await?;
    let first = jwt::issue_tokens(&account, None).await?.refresh_token;

    let refreshed = app
        .post("/api/auth/studio/refresh")
        .json(json!({ "refresh_token": first }))
        .await;
    refreshed.assert_ok().assert_json_path("user.id", account.id);
    let second = refreshed.json()["refresh_token"].clone();

    for spent in [json!(first), second] {
        app.post("/api/auth/studio/refresh")
            .json(json!({ "refresh_token": spent }))
            .await
            .assert_unauthorized();
    }

    let token = jwt::issue_tokens(&account, None).await?.refresh_token;
    app.post("/api/auth/studio/logout")
        .json(json!({ "refresh_token": token }))
        .await
        .assert_no_content();
    app.post("/api/auth/studio/refresh")
        .json(json!({ "refresh_token": token }))
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn google_sign_in_returns_to_the_studio_page_and_nowhere_else(app: Application) -> laravel::Result<()> {
    let account = Account::factory().create().await?;
    let _http = client::fake()
        .with("oauth2.googleapis.com/token", json!({ "access_token": "token" }))
        .with(
            "openidconnect.googleapis.com/v1/userinfo",
            json!({ "sub": "google-1", "email": account.email, "email_verified": true }),
        );

    for (return_to, target) in [
        (
            "%2Fstudio%2Fauthorize%3Fport%3D5000%26state%3Dabc",
            "/studio/authorize?port=5000&state=abc",
        ),
        ("https%3A%2F%2Fevil.example", "/home"),
        ("%2F%2Fevil.example%2Fstudio%2Fauthorize%3F", "/home"),
    ] {
        let redirect = app
            .get(format!("/api/auth/google/redirect?return_to={return_to}"))
            .await;
        let location = redirect.header("location").expect("a location").to_owned();
        let state = location
            .split(['?', '&'])
            .find_map(|pair| pair.strip_prefix("state="))
            .expect("a state");

        app.get(format!("/api/auth/google/callback?code=code&state={state}"))
            .await
            .assert_redirect_to(target);
    }

    Ok(())
}
