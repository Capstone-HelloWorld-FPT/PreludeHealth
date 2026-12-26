use app::mail::VerificationOtpEmail;
use app::models::Account;
use app::services::{jwt, otp};
use laravel::mail;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::prelude::*;

#[laravel::test]
async fn an_account_may_have_a_phone_instead_of_an_email(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let account = create!(Account::factory() {
        email: None::<String>,
        phone: "0901234567",
    })
    .await?;
    let token = jwt::issue_tokens(&account, None).await?.access_token;

    let me = app.get("/api/auth/me").token(&token).await.assert_ok().json();
    assert!(me["account"]["email"].is_null());
    assert_eq!(me["account"]["phone"], "0901234567");

    assert!(!account.is_super_admin());
    otp::send_verification_otp(&account).await?;
    assert!(mail.queued::<VerificationOtpEmail>().is_empty());

    Ok(())
}

#[laravel::test]
async fn an_account_needs_an_email_or_a_phone(_app: Application) -> laravel::Result<()> {
    let created = create!(Account::factory() {
        email: None::<String>,
    })
    .await;

    assert!(created.is_err());
    assert_eq!(Account::query().count().await?, 0);

    Ok(())
}
