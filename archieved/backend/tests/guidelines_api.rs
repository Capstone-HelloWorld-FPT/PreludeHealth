use app::models::{Account, PermissionNode, SubjectType};
use app::services::jwt;
use app::services::permissions::NodePattern;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::prelude::*;
use serde_json::Value;

async fn token_with(node: &str) -> laravel::Result<String> {
    let account = Account::factory().create().await?;
    create!(PermissionNode {
        subject_type: SubjectType::Account,
        subject_id: account.id,
        node: NodePattern::new(node),
        allowed: true,
    })
    .await?;
    Ok(jwt::issue_tokens(&account, None).await?.access_token)
}

fn decree(number: &str, issued_on: &str) -> Value {
    json!({
        "document_number": number,
        "title": "Hướng dẫn quy trình kỹ thuật chuyên ngành Phục hồi chức năng",
        "kind": "procedure",
        "issued_on": issued_on,
    })
}

#[laravel::test]
async fn adding_a_replacement_retires_the_old_guideline(app: Application) -> laravel::Result<()> {
    let token = token_with("guidelines.*").await?;

    let old = app
        .post("/api/guidelines")
        .token(&token)
        .json(decree("54 /qđ-byt", "2014-01-06"))
        .await;
    old.assert_created()
        .assert_json_path("guideline.document_number", "54/QĐ-BYT")
        .assert_json_path("guideline.effective_on", "2014-01-06");

    let mut replacement = decree("3553/QĐ-BYT", "2025-11-14");
    replacement["replaces"] = json!([old.json()["guideline"]["id"]]);
    app.post("/api/guidelines")
        .token(&token)
        .json(replacement)
        .await
        .assert_created();

    let mut upcoming = decree("99/QĐ-BYT", "2025-11-14");
    upcoming["effective_on"] = json!("2999-01-01");
    app.post("/api/guidelines")
        .token(&token)
        .json(upcoming)
        .await
        .assert_created();

    app.get("/api/guidelines")
        .token(&token)
        .await
        .assert_ok()
        .assert_json_path("guidelines.0.validity", "upcoming")
        .assert_json_path("guidelines.1.validity", "in_force")
        .assert_json_path("guidelines.2.validity", "replaced");

    Ok(())
}

#[laravel::test]
async fn mistakes_are_reported_on_their_field(app: Application) -> laravel::Result<()> {
    let token = token_with("guidelines.*").await?;
    let first = decree("54/QĐ-BYT", "2014-01-06");
    app.post("/api/guidelines")
        .token(&token)
        .json(first.clone())
        .await
        .assert_created();

    let mut early = decree("55/QĐ-BYT", "2014-01-06");
    early["effective_on"] = json!("2014-01-05");
    for (input, field) in [
        (first, "document_number"),
        (decree("hello", "2014-01-06"), "document_number"),
        (early, "effective_on"),
    ] {
        let response = app.post("/api/guidelines").token(&token).json(input).await;
        response.assert_unprocessable();
        assert!(response.json()["errors"][field].is_array(), "{field}");
    }

    Ok(())
}

#[laravel::test]
async fn viewing_does_not_allow_adding(app: Application) -> laravel::Result<()> {
    let token = token_with("guidelines.view").await?;

    app.get("/api/guidelines").token(&token).await.assert_ok();
    app.post("/api/guidelines")
        .token(&token)
        .json(decree("54/QĐ-BYT", "2014-01-06"))
        .await
        .assert_forbidden();

    Ok(())
}
