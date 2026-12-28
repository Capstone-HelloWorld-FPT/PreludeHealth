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
    Account, BlockKind, BlockStatus, BoundingBox, Guideline, GuidelineBlock, GuidelineBlockEdit, GuidelineFile,
    GuidelinePageClaim, GuidelineRevision, PageList, RevisionStatus, StitchMode,
};
use serde::Serialize;

const EMPTY_APPROVAL: &str = "An empty block can't be approved. Exclude it instead.";
const CLAIM_TTL_MINUTES: i64 = 30;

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
    pub continues_previous: Option<bool>,
}

pub struct BlockChange {
    pub lock_version: i32,
    pub markdown: Option<String>,
    pub status: Option<BlockStatus>,
    pub stitch_mode: Option<StitchMode>,
}

#[derive(Serialize, db::FromRow)]
pub struct ActiveClaim {
    pub user_id: i64,
    pub user_name: String,
    pub first_page: i32,
    pub last_page: i32,
    pub expires_at: Timestamp,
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

pub async fn start(guideline: &Guideline, account: &Account, draft: NewDraft) -> laravel::Result<GuidelineRevision> {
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
        if revisions.iter().any(|revision| {
            matches!(
                revision.status,
                RevisionStatus::Draft | RevisionStatus::InReview | RevisionStatus::Approved
            )
        }) {
            laravel::abort!(
                409,
                "{} already has a draft. Open it instead.",
                guideline.document_number
            );
        }

        let file = find_or_create_file(guideline, account, &draft).await?;
        create!(GuidelineRevision {
            guideline_id: guideline.id,
            guideline_file_id: file.id,
            number: revisions.iter().map(|revision| revision.number).max().unwrap_or(0) + 1,
            import_key: draft.import_key,
            engine: draft.engine,
            engine_version: draft.engine_version,
            created_by: Some(account.id),
        })
        .await
    })
    .await
}

async fn find_or_create_file(
    guideline: &Guideline,
    account: &Account,
    draft: &NewDraft,
) -> laravel::Result<GuidelineFile> {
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
        uploaded_by: Some(account.id),
    })
    .await
}

/// Adds whole pages. A page is extracted once per draft: sending the same blocks again changes
/// nothing, and another extraction of it is refused rather than mixed in.
pub async fn add_pages(revision: &GuidelineRevision, account: &Account, blocks: Vec<NewBlock>) -> laravel::Result<()> {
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
            .map(|block| BlockRow::new(block, revision.id, account.id, now))
            .collect();
        if rows.is_empty() {
            return Ok(());
        }
        db::query!(
            "INSERT INTO guideline_blocks (id, revision_id, page, position, kind, bbox, raw_markdown, markdown, \
             status, continues_previous, edited_by, reviewed_by, reviewed_at, created_at, updated_at) \
             VALUES {...rows(id, revision_id, page, position, kind, bbox, raw_markdown, markdown, status, \
             continues_previous, edited_by, reviewed_by, reviewed_at, created_at, updated_at)}"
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
    continues_previous: Option<bool>,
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
            continues_previous: block.continues_previous,
            edited_by: edited.then_some(user_id),
            reviewed_by: reviewed.then_some(user_id),
            reviewed_at: reviewed.then_some(now),
            created_at: now,
            updated_at: now,
        }
    }
}

/// Saves a change made to the version the person was looking at. New text needs approving again.
pub async fn update_block(
    block: &GuidelineBlock,
    account: &Account,
    change: BlockChange,
) -> laravel::Result<BlockUpdate> {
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
        let continues_previous = match change.stitch_mode {
            Some(mode) => mode.to_db(),
            None => block.continues_previous,
        };
        let stitch_changed = continues_previous != block.continues_previous;
        if !edited && status == block.status && !stitch_changed {
            return Ok(BlockUpdate::Saved(block));
        }
        if status == BlockStatus::Approved && markdown.is_empty() {
            invalid!(status => EMPTY_APPROVAL);
        }

        let lock_version = block.lock_version + 1;
        create!(GuidelineBlockEdit {
            block_id: block.id,
            actor_id: Some(account.id),
            lock_version,
            markdown_before: block.markdown.clone(),
            markdown_after: markdown.clone(),
            status_before: block.status,
            status_after: status,
        })
        .await?;

        let reviewed = status != BlockStatus::Pending;
        let edited_by = if edited || stitch_changed {
            Some(account.id)
        } else {
            block.edited_by
        };
        update!(block {
            markdown,
            status,
            continues_previous,
            lock_version,
            edited_by,
            reviewed_by: reviewed.then_some(account.id),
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
        GuidelinePageClaim::query()
            .filter(GuidelinePageClaim::revision_id.eq(revision.id))
            .delete()
            .await?;

        Ok(())
    })
    .await
}

/// Records intentionally blank PDF pages (e.g. cover/separator pages) so QA gates don't flag them.
pub async fn update_blank_pages(revision: &GuidelineRevision, mut pages: Vec<i32>) -> laravel::Result<Vec<i32>> {
    db::transaction(async |_| {
        let mut revision = GuidelineRevision::query()
            .filter(GuidelineRevision::id.eq(revision.id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;
        require_draft(&revision)?;

        let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
        if pages.iter().any(|&page| page < 1 || page > file.page_count) {
            invalid!(blank_pages => format!("Pages must be between 1 and {}.", file.page_count));
        }
        pages.sort_unstable();
        pages.dedup();

        let blank_pages = PageList(pages.clone());
        update!(revision { blank_pages }).await?;

        Ok(pages)
    })
    .await
}

/// Active (unexpired) soft page-range claims on a revision for Shared Workspace coordination.
pub async fn active_claims(revision_id: i64) -> laravel::Result<Vec<ActiveClaim>> {
    let now = Timestamp::from(laravel::now());
    db::query!(
        "SELECT c.user_id, \
         coalesce(nullif(concat_ws(' ', u.first_name, u.middle_name, u.last_name), ''), u.email) AS user_name, \
         c.first_page, c.last_page, c.expires_at \
         FROM guideline_page_claims c \
         JOIN accounts u ON u.id = c.user_id \
         WHERE c.revision_id = {revision_id} AND c.expires_at > {now} \
         ORDER BY c.first_page ASC, c.user_id ASC"
    )
    .select_as::<ActiveClaim>()
    .await
}

/// Claims (or refreshes) a page range for `user` on an open draft revision.
pub async fn upsert_claim(
    revision: &GuidelineRevision,
    account: &Account,
    first_page: i32,
    last_page: i32,
) -> laravel::Result<Vec<ActiveClaim>> {
    db::transaction(async |_| {
        let revision = GuidelineRevision::query()
            .filter(GuidelineRevision::id.eq(revision.id))
            .shared_lock()
            .first()
            .await?
            .or_abort(404)?;
        require_draft(&revision)?;

        let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
        if first_page < 1 || last_page < first_page || last_page > file.page_count {
            invalid!(first_page => format!("Page range must be within 1..={}.", file.page_count));
        }

        let now = laravel::now();
        let expires_at = Timestamp::from(now.clone() + CLAIM_TTL_MINUTES.minutes());
        let now_ts = Timestamp::from(now);
        let revision_id = revision.id;
        let user_id = account.id;

        db::query!(
            "INSERT INTO guideline_page_claims (revision_id, user_id, first_page, last_page, expires_at, created_at, updated_at) \
             VALUES ({revision_id}, {user_id}, {first_page}, {last_page}, {expires_at}, {now_ts}, {now_ts}) \
             ON CONFLICT (revision_id, user_id) DO UPDATE \
             SET first_page = EXCLUDED.first_page, last_page = EXCLUDED.last_page, \
                 expires_at = EXCLUDED.expires_at, updated_at = EXCLUDED.updated_at"
        )
        .insert()
        .await?;

        active_claims(revision_id).await
    })
    .await
}

/// Releases `user`'s soft page claim on a revision.
pub async fn release_claim(revision: &GuidelineRevision, account: &Account) -> laravel::Result<()> {
    GuidelinePageClaim::query()
        .filter(GuidelinePageClaim::revision_id.eq(revision.id) & GuidelinePageClaim::user_id.eq(account.id))
        .delete()
        .await?;
    Ok(())
}

/// Delta sync helper: returns blocks modified after `since` so Shared Workspace editors stay live.
pub async fn blocks_updated_after(revision_id: i64, since: Timestamp) -> laravel::Result<Vec<GuidelineBlock>> {
    GuidelineBlock::query()
        .filter(GuidelineBlock::revision_id.eq(revision_id) & GuidelineBlock::updated_at.gt(since))
        .order_by(GuidelineBlock::page.asc())
        .order_by(GuidelineBlock::position.asc())
        .get()
        .await
}

/// Forks a published or archived revision into a new open draft, reusing its PDF and blocks so
/// editors can make corrections without running OCR again.
pub async fn clone_from(source: &GuidelineRevision, account: &Account) -> laravel::Result<GuidelineRevision> {
    db::transaction(async |_| {
        let guideline = Guideline::query()
            .filter(Guideline::id.eq(source.guideline_id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;

        let source = GuidelineRevision::query()
            .filter(GuidelineRevision::id.eq(source.id))
            .shared_lock()
            .first()
            .await?
            .or_abort(404)?;
        if !matches!(source.status, RevisionStatus::Published | RevisionStatus::Archived) {
            laravel::abort!(
                409,
                "Only a published or archived revision can be forked into a new draft."
            );
        }

        let revisions = GuidelineRevision::query()
            .filter(GuidelineRevision::guideline_id.eq(guideline.id))
            .get()
            .await?;
        if revisions.iter().any(|revision| {
            matches!(
                revision.status,
                RevisionStatus::Draft | RevisionStatus::InReview | RevisionStatus::Approved
            )
        }) {
            laravel::abort!(
                409,
                "{} already has an open revision. Open it instead.",
                guideline.document_number
            );
        }

        let next_number = revisions.iter().map(|r| r.number).max().unwrap_or(0) + 1;
        let created = create!(GuidelineRevision {
            guideline_id: guideline.id,
            guideline_file_id: source.guideline_file_id,
            number: next_number,
            import_key: laravel::str::uuid(),
            engine: source.engine.clone(),
            engine_version: source.engine_version.clone(),
            blank_pages: source.blank_pages.clone(),
            created_by: Some(account.id),
        })
        .await?;

        let source_id = source.id;
        let target_id = created.id;
        let now = Timestamp::from(laravel::now());
        db::query!(
            "INSERT INTO guideline_blocks \
             (id, revision_id, section_id, page, position, kind, bbox, raw_markdown, markdown, \
              status, continues_previous, lock_version, edited_by, reviewed_by, reviewed_at, created_at, updated_at) \
             SELECT gen_random_uuid(), {target_id}, NULL, page, position, kind, bbox, raw_markdown, markdown, \
              status, continues_previous, 1, edited_by, reviewed_by, reviewed_at, {now}, {now} \
             FROM guideline_blocks \
             WHERE revision_id = {source_id} \
             ORDER BY page ASC, position ASC"
        )
        .insert()
        .await?;

        Ok(created)
    })
    .await
}

fn require_draft(revision: &GuidelineRevision) -> laravel::Result<()> {
    if revision.status != RevisionStatus::Draft {
        laravel::abort!(409, "This draft is closed. Reload the list of guidelines.");
    }
    Ok(())
}
