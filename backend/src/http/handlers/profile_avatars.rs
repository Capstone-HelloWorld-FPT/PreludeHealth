use laravel::http::NoContent;
use laravel::model::update;
use laravel::prelude::*;
use laravel::storage::{self, NotFound, TooLarge};
use laravel::validation::invalid;
use serde_json::json;

use crate::config::filesystems::PRIVATE_DISK;
use crate::http::handlers::auth::AuthAccount;
use crate::models::Account;
use crate::services::avatars;
use crate::services::imgproxy::{self, Format};

#[laravel::input]
#[validate(authenticated)]
pub struct AvatarInput {
    /// The staging key from `POST /api/profile/avatar-uploads`, after the browser uploaded to it.
    #[validate(required, max_length(255))]
    pub key: String,
}

/// Square sizes the API serves, so imgproxy only ever renders a handful of variants...
const SIZES: [u32; 4] = [64, 128, 256, 512];

#[laravel::query]
pub struct AvatarQuery {
    pub size: Option<u32>,
}

/// The account's avatar, resized and re-encoded by the private imgproxy for this browser.
pub async fn show(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<AvatarQuery>,
    request: Request,
) -> laravel::Result<Response> {
    let Some(path) = account.avatar_path.as_deref() else {
        return Err(laravel::abort(404));
    };

    let size = query
        .size
        .and_then(|wanted| SIZES.into_iter().find(|size| *size >= wanted))
        .unwrap_or(128);
    let format = Format::negotiate(request.header("accept"));
    let avatar = imgproxy::square(path, size, format).await?;

    // imgproxy marks every image public for a year; a patient's photo must not be cached...
    Ok(avatar.with_headers([
        ("content-type", format.content_type()),
        ("cache-control", "private, no-store"),
        ("vary", "Accept"),
    ]))
}

pub async fn update(
    Authenticated(mut account): Authenticated<Account>,
    Valid(input): Valid<AvatarInput>,
) -> laravel::Result<Json<serde_json::Value>> {
    if !avatars::is_staging_key_of(&account, &input.key) {
        invalid!(key => "This upload does not belong to you.");
    }

    let disk = storage::disk(PRIVATE_DISK)?;
    let original = match disk.get_with_limit(&input.key, avatars::MAX_UPLOAD_BYTES).await {
        Err(error) if error.is::<NotFound>() => invalid!(key => "The upload was not found. Please try again."),
        Err(error) if error.is::<TooLarge>() => {
            disk.delete(&input.key).await?;
            invalid!(key => "The image may not be larger than 5 MB.");
        }
        original => original?,
    };
    disk.delete(&input.key).await?;

    let Some(avatar) = avatars::normalize(original.to_vec()).await? else {
        invalid!(key => "The file must be a JPEG, PNG, GIF, BMP or WebP image.");
    };

    let path = avatars::stored_key(&account);
    let previous = account.avatar_path.clone();

    disk.put(&path, avatar).await?;
    update!(account {
        avatar_path: Some(path)
    })
    .await?;

    if let Some(previous) = previous {
        disk.delete(&previous).await?;
    }

    Ok(Json(json!({ "account": AuthAccount::from(account) })))
}

pub async fn destroy(Authenticated(mut account): Authenticated<Account>) -> laravel::Result<NoContent> {
    let Some(path) = account.avatar_path.clone() else {
        return Ok(NoContent);
    };

    update!(account {
        avatar_path: None::<String>
    })
    .await?;
    storage::disk(PRIVATE_DISK)?.delete(&path).await?;

    Ok(NoContent)
}
