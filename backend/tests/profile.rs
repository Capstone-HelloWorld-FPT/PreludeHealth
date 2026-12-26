use std::io::Cursor;

use app::config::filesystems::PRIVATE_DISK;
use app::models::Account;
use app::services::{avatars, jwt};
use image::{ImageFormat, Rgba, RgbaImage};
use laravel::http::client;
use laravel::prelude::*;
use laravel::storage;
use laravel::testing::prelude::*;
use serde_json::json;

async fn token_for(account: &Account) -> laravel::Result<String> {
    Ok(jwt::issue_tokens(account, None).await?.access_token)
}

fn png(width: u32, height: u32) -> Vec<u8> {
    let image = RgbaImage::from_pixel(width, height, Rgba([200, 40, 40, 128]));
    let mut bytes = Cursor::new(Vec::new());
    image
        .write_to(&mut bytes, ImageFormat::Png)
        .unwrap_or_else(|error| unreachable!("encoding a PNG in memory failed: {error}"));
    bytes.into_inner()
}

#[laravel::test]
async fn accounts_can_update_their_profile(app: Application) -> laravel::Result<()> {
    let account = Account::factory().create().await?;
    let token = token_for(&account).await?;

    app.patch("/api/profile")
        .token(&token)
        .json(json!({
            "first_name": "Linh",
            "middle_name": null,
            "last_name": "Tran",
            "biological_sex": "intersex",
            "date_of_birth": "1990-01-31",
        }))
        .await
        .assert_ok()
        .assert_json_path("account.full_name", "Linh Tran")
        .assert_json_path("account.biological_sex", "intersex")
        .assert_json_path("account.date_of_birth", "1990-01-31");

    Ok(())
}

#[laravel::test]
async fn profile_updates_are_validated(app: Application) -> laravel::Result<()> {
    app.patch("/api/profile").json(json!({})).await.assert_unauthorized();

    let account = Account::factory().create().await?;
    let token = token_for(&account).await?;

    app.patch("/api/profile")
        .token(&token)
        .json(json!({
            "first_name": "",
            "last_name": "Tran",
            "biological_sex": "female",
            "date_of_birth": "2999-01-01",
        }))
        .await
        .assert_unprocessable()
        .assert_invalid(&["first_name"]);

    app.patch("/api/profile")
        .token(&token)
        .json(json!({
            "first_name": "Linh",
            "last_name": "Tran",
            "biological_sex": "female",
            "date_of_birth": "2999-01-01",
        }))
        .await
        .assert_unprocessable()
        .assert_invalid(&["date_of_birth"]);

    Ok(())
}

#[laravel::test]
async fn an_uploaded_image_becomes_a_private_square_jpeg_avatar(app: Application) -> laravel::Result<()> {
    let disk = storage::fake(PRIVATE_DISK)?;
    let account = Account::factory().create().await?;
    let token = token_for(&account).await?;
    let key = avatars::staging_key(&account);
    disk.put(&key, png(900, 600)).await?;

    let response = app
        .put("/api/profile/avatar")
        .token(&token)
        .json(json!({ "key": key }))
        .await;
    response.assert_ok();

    disk.assert_missing(&key).await;
    let avatar_url = response.json()["account"]["avatar_url"]
        .as_str()
        .unwrap_or_default()
        .to_owned();
    assert!(avatar_url.starts_with("/api/profile/avatar?v="));

    let account = Account::find_or_fail(account.id).await?;
    let path = account.avatar_path.clone().unwrap_or_default();
    let stored = image::load_from_memory(&disk.get(&path).await?)
        .unwrap_or_else(|error| unreachable!("the stored avatar is not an image: {error}"));
    assert_eq!((stored.width(), stored.height()), (512, 512));

    let http = client::fake().with(
        "*/rs:fill:256:256/q:80/plain/s3://prelude-private/avatars/*@webp",
        "webp-bytes",
    );
    app.get("/api/profile/avatar?size=200")
        .token(&token)
        .header("accept", "image/webp,*/*")
        .await
        .assert_ok()
        .assert_header("content-type", "image/webp")
        .assert_header("cache-control", "private, no-store");
    http.assert_sent_count(1);
    drop(http);

    app.delete("/api/profile/avatar")
        .token(&token)
        .await
        .assert_no_content();
    disk.assert_missing(&path).await;
    app.get("/api/profile/avatar").token(&token).await.assert_not_found();

    Ok(())
}

#[laravel::test]
async fn accounts_cannot_claim_uploads_that_are_not_theirs_or_not_images(app: Application) -> laravel::Result<()> {
    let disk = storage::fake(PRIVATE_DISK)?;
    let account = Account::factory().create().await?;
    let other = Account::factory().create().await?;
    let token = token_for(&account).await?;

    let others_key = avatars::staging_key(&other);
    disk.put(&others_key, png(64, 64)).await?;

    for key in [others_key.as_str(), "avatars/1/whatever.jpg", "avatar-uploads/../x"] {
        app.put("/api/profile/avatar")
            .token(&token)
            .json(json!({ "key": key }))
            .await
            .assert_unprocessable()
            .assert_invalid(&["key"]);
    }
    disk.assert_exists(&others_key).await;

    let text_key = avatars::staging_key(&account);
    disk.put(&text_key, "<svg onload=alert(1)>").await?;

    app.put("/api/profile/avatar")
        .token(&token)
        .json(json!({ "key": text_key }))
        .await
        .assert_unprocessable()
        .assert_invalid(&["key"]);
    disk.assert_missing(&text_key).await;

    Ok(())
}

#[laravel::test]
async fn unconfirmed_uploads_are_pruned_once_stale(_app: Application) -> laravel::Result<()> {
    let disk = storage::fake(PRIVATE_DISK)?;
    let account = Account::factory().create().await?;
    let key = avatars::staging_key(&account);
    disk.put(&key, png(8, 8)).await?;
    disk.put("avatars/1/kept.jpg", png(8, 8)).await?;

    avatars::prune_stale_uploads().await?;
    disk.assert_exists(&key).await;

    avatars::prune_uploads_older_than(std::time::Duration::ZERO).await?;
    disk.assert_missing(&key).await;
    disk.assert_exists("avatars/1/kept.jpg").await;

    Ok(())
}
