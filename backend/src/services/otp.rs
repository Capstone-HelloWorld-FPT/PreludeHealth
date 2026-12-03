use laravel::mail;
use laravel::model::{create, update};
use laravel::prelude::*;
use rand::RngExt;

use crate::config::auth::AuthConfig;
use crate::mail::VerificationOtpEmail;
use crate::models::{EmailVerificationCode, User};
use crate::services::jwt::sha256_hex;

const MAX_OTP_ATTEMPTS: i32 = 5;

pub async fn send_verification_otp(user: &User) -> laravel::Result<()> {
    clear_codes(user.id).await?;

    let config = laravel::config();
    let auth = config.section::<AuthConfig>();
    let code = format!("{:06}", rand::rng().random_range(0..1_000_000u32));
    let expires_at = laravel::now().plus(auth.otp_ttl_minutes.minutes());

    create!(EmailVerificationCode {
        user_id: user.id,
        code_hash: sha256_hex(&code),
        expires_at: expires_at.timestamp(),
    })
    .await?;

    mail::to(user)
        .queue(VerificationOtpEmail {
            first_name: user.first_name.clone(),
            code,
            minutes: auth.otp_ttl_minutes,
        })
        .await?;

    Ok(())
}

pub async fn verify_otp(user: &User, code: &str) -> laravel::Result<bool> {
    let Some(mut record) = EmailVerificationCode::query()
        .filter(EmailVerificationCode::user_id.eq(user.id))
        .order_by(EmailVerificationCode::id.desc())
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

    clear_codes(user.id).await?;
    Ok(true)
}

async fn clear_codes(user_id: i64) -> laravel::Result<()> {
    let existing = EmailVerificationCode::query()
        .filter(EmailVerificationCode::user_id.eq(user_id))
        .get()
        .await?;

    for code in existing {
        code.delete().await?;
    }

    Ok(())
}
