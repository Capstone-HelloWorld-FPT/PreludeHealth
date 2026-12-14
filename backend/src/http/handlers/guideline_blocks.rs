use laravel::http::NoContent;
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::json;

use crate::models::{BlockKind, BlockStatus, BoundingBox, GuidelineBlock, GuidelinePolicy, GuidelineRevision, User};
use crate::services::guideline_drafts::{self, BlockChange, BlockUpdate, NewBlock};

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
    #[serde(default)]
    #[validate(max_length(200_000))]
    pub raw_markdown: String,
    #[serde(default)]
    #[validate(max_length(200_000))]
    pub markdown: String,
    #[validate(required)]
    pub status: BlockStatus,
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
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    revision: GuidelineRevision,
    Valid(input): Valid<StoreBlocks>,
) -> laravel::Result<NoContent> {
    if input.blocks.iter().any(|block| block.status == BlockStatus::Approved) {
        user.authorize(GuidelinePolicy::review, ()).await?;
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
            raw_markdown: block.raw_markdown,
            markdown: block.markdown,
            status: block.status,
        })
        .collect();
    guideline_drafts::add_pages(&revision, &user, blocks).await?;

    Ok(NoContent)
}

/// Answers `409` with the block as it stands when someone else changed it first.
pub async fn update(
    Authenticated(user): Authenticated<User>,
    block: GuidelineBlock,
    Valid(input): Valid<UpdateBlock>,
) -> laravel::Result<Response> {
    if input.markdown.is_some() {
        user.authorize(GuidelinePolicy::edit, ()).await?;
    }
    if input.status.is_some() {
        user.authorize(GuidelinePolicy::review, ()).await?;
    }

    let change = BlockChange {
        lock_version: input.lock_version,
        markdown: input.markdown,
        status: input.status,
    };
    Ok(match guideline_drafts::update_block(&block, &user, change).await? {
        BlockUpdate::Saved(block) => Json(json!({ "block": block })).into_response(),
        BlockUpdate::Stale(block) => (
            StatusCode::CONFLICT,
            Json(json!({ "message": "Someone else has changed this block.", "block": block })),
        )
            .into_response(),
    })
}
