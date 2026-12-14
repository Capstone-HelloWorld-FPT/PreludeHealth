use std::collections::HashSet;

use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{BlockStatus, GuidelineFile, GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_outline::Outline;
use crate::services::guideline_publishing;

/// The sections and search chunks the revision's blocks make, with what still stands in the way of
/// approving them.
pub async fn show(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
) -> laravel::Result<Json<Value>> {
    user.authorize(GuidelinePolicy::view_any, ()).await?;

    let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
    let blocks = guideline_publishing::blocks_of(&revision).await?;
    let pages: HashSet<i32> = blocks.iter().map(|block| block.page).collect();
    let missing_pages = (1..=file.page_count).filter(|page| !pages.contains(page)).count();
    let pending_blocks = blocks
        .iter()
        .filter(|block| block.status == BlockStatus::Pending)
        .count();
    let Outline { sections, chunks } = Outline::of_blocks(&blocks);

    Ok(Json(json!({
        "sections": sections,
        "chunks": chunks,
        "pending_blocks": pending_blocks,
        "missing_pages": missing_pages,
        "page_count": file.page_count,
    })))
}
