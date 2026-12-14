//! The shared draft of a guideline: started from the Studio with a PDF, filled with the blocks
//! extracted from it, then corrected and approved block by block. Every step may be sent again after
//! a lost connection, and none overwrites what someone else has done since.

use std::collections::HashSet;

use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;

use crate::models::{
    BlockKind, BlockStatus, BoundingBox, Guideline, GuidelineBlock, GuidelineBlockEdit, GuidelineFile,
    GuidelineRevision, RevisionStatus, User,
};

const EMPTY_APPROVAL: &str = "An empty block can't be approved. Exclude it instead.";

pub struct NewDraft {
    pub import_key: Uuid,
    pub engine: String,
    pub engine_version: Option<String>,
    pub sha256: String,
    pub file_name: String,
    pub size_bytes: i64,
    pub page_count: i32,
}

pub struct NewBlock {
    pub id: Uuid,
    pub page: i32,
    pub position: i32,
    pub kind: BlockKind,
    pub bbox: BoundingBox,
    pub raw_markdown: String,
    pub markdown: String,
    pub status: BlockStatus,
}

pub struct BlockChange {
    pub lock_version: i32,
    pub markdown: Option<String>,
    pub status: Option<BlockStatus>,
}

pub enum BlockUpdate {
    Saved(GuidelineBlock),
    /// Someone changed the block first: this is how it stands now.
    Stale(GuidelineBlock),
}

/// Where a PDF lives on the private disk. Named by its content, so storing it twice is harmless.
pub fn file_path(sha256: &str) -> String {
    format!("guidelines/{sha256}.pdf")
}

pub async fn start(guideline: &Guideline, user: &User, draft: NewDraft) -> laravel::Result<GuidelineRevision> {
    db::transaction(async |_| {
        // One import at a time per guideline, so that two admins can't both find it without a draft.
        Guideline::query()
            .filter(Guideline::id.eq(guideline.id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;

        let sent_before = GuidelineRevision::query()
            .filter(GuidelineRevision::import_key.eq(draft.import_key))
            .first()
            .await?;
        if let Some(revision) = sent_before {
            if revision.guideline_id != guideline.id || revision.status != RevisionStatus::Draft {
                laravel::abort!(409, "This import has already been used.");
            }
            return Ok(revision);
        }

        let revisions = GuidelineRevision::query()
            .filter(GuidelineRevision::guideline_id.eq(guideline.id))
            .get()
            .await?;
        if revisions
            .iter()
            .any(|revision| matches!(revision.status, RevisionStatus::Draft | RevisionStatus::Approved))
        {
            laravel::abort!(
                409,
                "{} already has a draft. Open it instead.",
                guideline.document_number
            );
        }

        let file = find_or_create_file(guideline, user, &draft).await?;
        create!(GuidelineRevision {
            guideline_id: guideline.id,
            guideline_file_id: file.id,
            number: revisions.iter().map(|revision| revision.number).max().unwrap_or(0) + 1,
            import_key: draft.import_key,
            engine: draft.engine,
            engine_version: draft.engine_version,
            created_by: Some(user.id),
        })
        .await
    })
    .await
}

async fn find_or_create_file(guideline: &Guideline, user: &User, draft: &NewDraft) -> laravel::Result<GuidelineFile> {
    let known = GuidelineFile::query()
        .filter(GuidelineFile::sha256.eq(draft.sha256.as_str()))
        .first()
        .await?;
    if let Some(file) = known {
        if file.guideline_id != guideline.id {
            let owner = Guideline::find(file.guideline_id).await?.or_abort(404)?;
            invalid!(file => format!("This PDF already belongs to {}.", owner.document_number));
        }
        return Ok(file);
    }

    create!(GuidelineFile {
        guideline_id: guideline.id,
        sha256: draft.sha256.clone(),
        original_name: draft.file_name.clone(),
        size_bytes: draft.size_bytes,
        page_count: draft.page_count,
        uploaded_by: Some(user.id),
    })
    .await
}

/// Adds whole pages. A page is extracted once per draft: sending the same blocks again changes
/// nothing, and another extraction of it is refused rather than mixed in.
pub async fn add_pages(revision: &GuidelineRevision, user: &User, blocks: Vec<NewBlock>) -> laravel::Result<()> {
    let added = db::transaction(async |_| {
        let revision = GuidelineRevision::query()
            .filter(GuidelineRevision::id.eq(revision.id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;
        require_draft(&revision)?;

        let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
        if blocks.iter().any(|block| block.page > file.page_count) {
            invalid!(blocks => format!("The PDF has only {} pages.", file.page_count));
        }

        if blocks
            .iter()
            .any(|block| block.status == BlockStatus::Approved && block.markdown.trim().is_empty())
        {
            invalid!(blocks => EMPTY_APPROVAL);
        }

        let sent: HashSet<Uuid> = blocks.iter().map(|block| block.id).collect();
        let pages: HashSet<i32> = blocks.iter().map(|block| block.page).collect();
        let present = GuidelineBlock::query()
            .filter(
                GuidelineBlock::revision_id.eq(revision.id)
                    & GuidelineBlock::page.is_in(pages.into_iter().collect::<Vec<_>>()),
            )
            .get()
            .await?;
        if let Some(block) = present.iter().find(|block| !sent.contains(&block.id)) {
            laravel::abort!(409, "Page {} is already in this draft.", block.page);
        }

        let present: HashSet<Uuid> = present.iter().map(|block| block.id).collect();
        let now = Timestamp::from(laravel::now());
        let rows: Vec<BlockRow> = blocks
            .into_iter()
            .filter(|block| !present.contains(&block.id))
            .map(|block| BlockRow::new(block, revision.id, user.id, now))
            .collect();
        if rows.is_empty() {
            return Ok(());
        }
        db::query!(
            "INSERT INTO guideline_blocks (id, revision_id, page, position, kind, bbox, raw_markdown, markdown, \
             status, edited_by, reviewed_by, reviewed_at, created_at, updated_at) \
             VALUES {...rows(id, revision_id, page, position, kind, bbox, raw_markdown, markdown, status, \
             edited_by, reviewed_by, reviewed_at, created_at, updated_at)}"
        )
        .insert()
        .await?;

        Ok(())
    })
    .await;

    match added {
        // Blocks keep their ids for good, so these were sent to another draft before.
        Err(error) if db::is_unique_violation(&error) => {
            laravel::abort!(409, "These blocks already belong to another draft.");
        }
        added => added,
    }
}

struct BlockRow {
    id: Uuid,
    revision_id: i64,
    page: i32,
    position: i32,
    kind: BlockKind,
    bbox: BoundingBox,
    raw_markdown: String,
    markdown: String,
    status: BlockStatus,
    edited_by: Option<i64>,
    reviewed_by: Option<i64>,
    reviewed_at: Option<Timestamp>,
    created_at: Timestamp,
    updated_at: Timestamp,
}

impl BlockRow {
    fn new(block: NewBlock, revision_id: i64, user_id: i64, now: Timestamp) -> Self {
        let markdown = Guideline::normalize_text(&block.markdown);
        let edited = markdown != Guideline::normalize_text(&block.raw_markdown);
        let reviewed = block.status != BlockStatus::Pending;
        Self {
            id: block.id,
            revision_id,
            page: block.page,
            position: block.position,
            kind: block.kind,
            bbox: block.bbox,
            raw_markdown: block.raw_markdown,
            markdown,
            status: block.status,
            edited_by: edited.then_some(user_id),
            reviewed_by: reviewed.then_some(user_id),
            reviewed_at: reviewed.then_some(now),
            created_at: now,
            updated_at: now,
        }
    }
}

/// Saves a change made to the version the person was looking at. New text needs approving again.
pub async fn update_block(block: &GuidelineBlock, user: &User, change: BlockChange) -> laravel::Result<BlockUpdate> {
    db::transaction(async |_| {
        // The revision first, as everything else locks it before its blocks.
        let revision = GuidelineRevision::query()
            .filter(GuidelineRevision::id.eq(block.revision_id))
            .shared_lock()
            .first()
            .await?
            .or_abort(404)?;
        require_draft(&revision)?;
        let mut block = GuidelineBlock::query()
            .filter(GuidelineBlock::id.eq(block.id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;
        if block.lock_version != change.lock_version {
            return Ok(BlockUpdate::Stale(block));
        }

        let markdown = change
            .markdown
            .map_or_else(|| block.markdown.clone(), |text| Guideline::normalize_text(&text));
        let edited = markdown != block.markdown;
        let status = match change.status {
            Some(status) => status,
            None if edited && block.status == BlockStatus::Approved => BlockStatus::Pending,
            None => block.status,
        };
        if !edited && status == block.status {
            return Ok(BlockUpdate::Saved(block));
        }
        if status == BlockStatus::Approved && markdown.is_empty() {
            invalid!(status => EMPTY_APPROVAL);
        }

        let lock_version = block.lock_version + 1;
        create!(GuidelineBlockEdit {
            block_id: block.id,
            actor_id: Some(user.id),
            lock_version,
            markdown_before: block.markdown.clone(),
            markdown_after: markdown.clone(),
            status_before: block.status,
            status_after: status,
        })
        .await?;

        let reviewed = status != BlockStatus::Pending;
        let edited_by = if edited { Some(user.id) } else { block.edited_by };
        update!(block {
            markdown,
            status,
            lock_version,
            edited_by,
            reviewed_by: reviewed.then_some(user.id),
            reviewed_at: reviewed.then(laravel::now),
        })
        .await?;

        Ok(BlockUpdate::Saved(block))
    })
    .await
}

pub async fn discard(revision: &GuidelineRevision) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = GuidelineRevision::query()
            .filter(GuidelineRevision::id.eq(revision.id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;
        require_draft(&revision)?;
        update!(revision {
            status: RevisionStatus::Discarded
        })
        .await?;

        Ok(())
    })
    .await
}

fn require_draft(revision: &GuidelineRevision) -> laravel::Result<()> {
    if revision.status != RevisionStatus::Draft {
        laravel::abort!(409, "This draft is closed. Reload the list of guidelines.");
    }
    Ok(())
}
