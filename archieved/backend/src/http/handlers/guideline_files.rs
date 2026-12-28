use laravel::prelude::*;
use laravel::storage;

use crate::config::filesystems::PRIVATE_DISK;
use crate::models::{Account, GuidelineFile, GuidelinePolicy};
use crate::services::guideline_drafts;

pub async fn show(
    Authenticated(account): Authenticated<Account>,
    file: GuidelineFile,
) -> laravel::Result<impl IntoResponse> {
    account.authorize(GuidelinePolicy::view_file, ()).await?;

    Ok(storage::disk(PRIVATE_DISK)?.response(&guideline_drafts::file_path(&file.sha256)))
}
