use laravel::prelude::*;
use laravel::storage;

use crate::config::filesystems::PRIVATE_DISK;
use crate::models::{GuidelineFile, GuidelinePolicy, User};
use crate::services::guideline_drafts;

pub async fn show(Authenticated(user): Authenticated<User>, file: GuidelineFile) -> laravel::Result<impl IntoResponse> {
    user.authorize(GuidelinePolicy::view_file, ()).await?;

    Ok(storage::disk(PRIVATE_DISK)?.response(&guideline_drafts::file_path(&file.sha256)))
}
