use laravel::http::Created;
use laravel::prelude::*;
use laravel::storage;
use serde_json::json;

use crate::config::filesystems::PRIVATE_UPLOADS_DISK;
use crate::models::Account;
use crate::services::avatars;

/// A presigned URL the browser uploads the raw image to. The file lands in a staging key that only
/// becomes the avatar once `PUT /api/profile/avatar` has checked and re-encoded it.
pub async fn store(Authenticated(account): Authenticated<Account>) -> laravel::Result<Response> {
    let key = avatars::staging_key(&account);
    let upload = storage::disk(PRIVATE_UPLOADS_DISK)?
        .temporary_upload_url(&key, 5.minutes())
        .await?;

    let headers: serde_json::Map<String, serde_json::Value> = upload
        .headers
        .iter()
        .filter_map(|(name, value)| Some((name.to_string(), value.to_str().ok()?.into())))
        .collect();

    Ok(Created(json!({
        "key": key,
        "url": upload.url,
        "method": upload.method.as_str(),
        "headers": headers,
        "max_bytes": avatars::MAX_UPLOAD_BYTES,
    }))
    .into_response())
}
