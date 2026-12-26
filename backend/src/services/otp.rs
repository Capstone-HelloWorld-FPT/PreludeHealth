use laravel::mail;
use laravel::model::{create, update};
use laravel::prelude::*;
use rand::RngExt;

use crate::config::auth::AuthConfig;
use crate::mail::VerificationOtpEmail;
use crate::models::{Account, VerificationCode};
use crate::services::jwt::sha256_hex;

const MAX_OTP_ATTEMPTS: i32 = 5;
const PURPOSE: &str = "verify_email";

pub async fn send_verification_otp(account: &Account) -> laravel::Result<()> {
    let Some(address) = account.mail_address() else {
        return Ok(());
    };

    clear_codes(account.id).await?;

    let config = laravel::config();
    let auth = config.section::<AuthConfig>();
    let code = format!("{:06}", rand::rng().random_range(0..1_000_000u32));
    let expires_at = laravel::now().plus(auth.otp_ttl_minutes.minutes());

    create!(VerificationCode {
        account_id: account.id,
        purpose: PURPOSE,
        code_hash: sha256_hex(&code),
        expires_at: expires_at.timestamp(),
    })
    .await?;

    mail::to(address)
        .queue(VerificationOtpEmail {
            first_name: account.first_name.clone(),
            code,
            minutes: auth.otp_ttl_minutes,
        })
        .await?;

    Ok(())
}

pub async fn verify_otp(account: &Account, code: &str) -> laravel::Result<bool> {
    let Some(mut record) = VerificationCode::query()
        .filter(VerificationCode::account_id.eq(account.id) & VerificationCode::purpose.eq(PURPOSE))
        .order_by(VerificationCode::id.desc())
        .first()
        .await?
    else {
        return Ok(false);
    };

    if record.expires_at <= laravel::now().timestamp() || record.attempts >= MAX_OTP_ATTEMPTS {
        return Ok(false);
    }

    if record.code_hash != sha256_hex(code) {
        update!(record {
            attempts: record.attempts + 1
        })
        .await?;
        return Ok(false);
    }

    clear_codes(account.id).await?;
    Ok(true)
}

async fn clear_codes(account_id: i64) -> laravel::Result<()> {
    let existing = VerificationCode::query()
        .filter(VerificationCode::account_id.eq(account_id) & VerificationCode::purpose.eq(PURPOSE))
        .get()
        .await?;

    for code in existing {
        code.delete().await?;
    }

    Ok(())
}
