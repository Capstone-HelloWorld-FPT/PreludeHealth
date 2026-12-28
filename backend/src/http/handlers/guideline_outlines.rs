use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{Account, GuidelineFile, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_outline::Outline;
use crate::services::guideline_publishing;

/// The sections, structure-aware chunks, and deterministic QA report for a revision.
pub async fn show(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::view_any, ()).await?;

    let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
    let blocks = guideline_publishing::blocks_of(&revision).await?;
    let built = Outline::build_with_report(&blocks, file.page_count, &revision.blank_pages.0);

    Ok(Json(json!({
        "sections": built.outline.sections,
        "chunks": built.outline.chunks,
        "report": built.report,
        "pending_blocks": built.report.stats.pending_blocks,
        "missing_pages": built.report.stats.missing_pages,
        "page_count": file.page_count,
        "blank_pages": revision.blank_pages,
    })))
}
