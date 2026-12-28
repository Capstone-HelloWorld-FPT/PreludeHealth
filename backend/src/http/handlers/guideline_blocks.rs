use laravel::http::NoContent;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde_json::{Value, json};

use crate::models::{
    Account, BlockKind, BlockStatus, BoundingBox, GuidelineBlock, GuidelinePolicy, GuidelineRevision, StitchMode,
};
use crate::services::guideline_drafts::{self, BlockChange, BlockUpdate, NewBlock};

#[laravel::query]
pub struct BlockSyncQuery {
    pub updated_after: Option<Timestamp>,
}

#[laravel::input]
#[validate(authorize(GuidelinePolicy::create))]
pub struct StoreBlocks {
    /// Whole pages, never part of one.
    #[validate(required, max_items(1000))]
    pub blocks: Vec<StoreBlock>,
}

#[laravel::input]
pub struct StoreBlock {
    #[validate(required)]
    pub id: Uuid,
    #[validate(required, min_value(1))]
    pub page: i32,
    #[validate(required, min_value(0))]
    pub position: i32,
    #[validate(required)]
    pub kind: BlockKind,
    #[validate(required)]
    pub bbox: BoundingBox,
    /// Blank for a picture without words, which validation reads as `None`.
    #[validate(max_length(200_000))]
    pub raw_markdown: Option<String>,
    #[validate(max_length(200_000))]
    pub markdown: Option<String>,
    #[validate(required)]
    pub status: BlockStatus,
    pub continues_previous: Option<bool>,
}

#[laravel::input]
#[validate(authenticated)]
pub struct UpdateBlock {
    /// The version this change was made to.
    #[validate(required)]
    pub lock_version: i32,
    #[validate(max_length(200_000))]
    pub markdown: Option<String>,
    pub status: Option<BlockStatus>,
    pub stitch_mode: Option<StitchMode>,
}

/// Delta sync endpoint for Prelude Studio's Shared Workspace: fetches blocks updated after `updated_after`,
/// along with active page claims and current revision status.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
    Query(query): Query<BlockSyncQuery>,
) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::view_any, ()).await?;

    let server_time = Timestamp::from(laravel::now());
    let blocks = match query.updated_after {
        Some(since) => guideline_drafts::blocks_updated_after(revision.id, since).await?,
        None => {
            GuidelineBlock::query()
                .filter(GuidelineBlock::revision_id.eq(revision.id))
                .order_by(GuidelineBlock::page.asc())
                .order_by(GuidelineBlock::position.asc())
                .get()
                .await?
        }
    };
    let claims = guideline_drafts::active_claims(revision.id).await?;

    Ok(Json(json!({
        "blocks": blocks,
        "claims": claims,
        "revision_status": revision.status,
        "review_note": revision.review_note,
        "blank_pages": revision.blank_pages,
        "server_time": server_time,
    })))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
    Valid(input): Valid<StoreBlocks>,
) -> laravel::Result<NoContent> {
    if input.blocks.iter().any(|block| block.status == BlockStatus::Approved) {
        account.authorize(GuidelinePolicy::edit, ()).await?;
    }

    let blocks = input
        .blocks
        .into_iter()
        .map(|block| NewBlock {
            id: block.id,
            page: block.page,
            position: block.position,
            kind: block.kind,
            bbox: block.bbox,
            raw_markdown: block.raw_markdown.unwrap_or_default(),
            markdown: block.markdown.unwrap_or_default(),
            status: block.status,
            continues_previous: block.continues_previous,
        })
        .collect();
    guideline_drafts::add_pages(&revision, &account, blocks).await?;

    Ok(NoContent)
}

/// Answers `409` with the block as it stands when someone else changed it first.
pub async fn update(
    Authenticated(account): Authenticated<Account>,
    block: GuidelineBlock,
    Valid(input): Valid<UpdateBlock>,
) -> laravel::Result<Response> {
    if input.markdown.is_some() || input.status.is_some() || input.stitch_mode.is_some() {
        account.authorize(GuidelinePolicy::edit, ()).await?;
    }

    let change = BlockChange {
        lock_version: input.lock_version,
        markdown: input.markdown,
        status: input.status,
        stitch_mode: input.stitch_mode,
    };
    Ok(match guideline_drafts::update_block(&block, &account, change).await? {
        BlockUpdate::Saved(block) => Json(json!({ "block": block })).into_response(),
        BlockUpdate::Stale(block) => (
            StatusCode::CONFLICT,
            Json(json!({ "message": "Someone else has changed this block.", "block": block })),
        )
            .into_response(),
    })
}
