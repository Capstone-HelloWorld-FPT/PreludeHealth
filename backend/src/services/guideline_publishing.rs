//! From a reviewed draft to what search reads: approving cuts the draft into sections and chunks,
//! publishing embeds the chunks and swaps them in for the guideline's previous revision.

use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;

use crate::config::ai::Ai;
use crate::jobs::PublishGuideline;
use crate::models::{
    Account, BlockIdList, Guideline, GuidelineBlock, GuidelineChunk, GuidelineFile, GuidelinePageClaim,
    GuidelineRevision, GuidelineSection, RevisionStatus,
};
use crate::services::ai;
use crate::services::guideline_outline::{Outline, OutlineChunk};

/// Few enough for one request to the embedding model.
const CHUNKS_PER_REQUEST: u64 = 16;

pub async fn blocks_of(revision: &GuidelineRevision) -> laravel::Result<Vec<GuidelineBlock>> {
    GuidelineBlock::query()
        .filter(GuidelineBlock::revision_id.eq(revision.id))
        .order_by(GuidelineBlock::page.asc())
        .order_by(GuidelineBlock::position.asc())
        .get()
        .await
}

/// Submits a completed draft from Prelude Studio into the Web Management review queue.
/// Freezes blocks once every blocking QA gate passes.
pub async fn submit(revision: &GuidelineRevision, account: &Account) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if revision.status != RevisionStatus::Draft {
            laravel::abort!(409, "Only an open draft can be submitted for review.");
        }
        let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
        let blocks = blocks_of(&revision).await?;
        let built = Outline::build_with_report(&blocks, file.page_count, &revision.blank_pages.0);
        if let Some(first_error) = built.report.blocking_errors.first() {
            laravel::abort!(409, "{}", first_error.message);
        }

        update!(revision {
            status: RevisionStatus::InReview,
            submitted_by: Some(account.id),
            submitted_at: Some(laravel::now()),
            review_note: None,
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

/// Pulls an unreviewed submission back to draft in Prelude Studio so editors can keep working.
pub async fn withdraw_submission(revision: &GuidelineRevision) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if revision.status != RevisionStatus::InReview {
            laravel::abort!(409, "Only a revision waiting for review can be withdrawn.");
        }
        update!(revision {
            status: RevisionStatus::Draft,
            submitted_by: None,
            submitted_at: None,
        })
        .await?;

        Ok(())
    })
    .await
}

/// Sends a submitted revision back to Prelude Studio with a mandatory reviewer note.
pub async fn request_changes(revision: &GuidelineRevision, account: &Account, note: String) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if revision.status != RevisionStatus::InReview {
            laravel::abort!(409, "Only a revision waiting for review can be returned for changes.");
        }
        update!(revision {
            status: RevisionStatus::Draft,
            review_note: Some(note.trim().to_owned()),
            review_requested_by: Some(account.id),
            review_requested_at: Some(laravel::now()),
        })
        .await?;

        Ok(())
    })
    .await
}

/// Closes the review on Web Management. Builds & locks sections and chunks unless reopened.
pub async fn approve(revision: &GuidelineRevision, account: &Account) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if revision.status != RevisionStatus::InReview {
            laravel::abort!(409, "This revision is not waiting for review. Reload the page.");
        }
        let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
        let blocks = blocks_of(&revision).await?;
        let built = Outline::build_with_report(&blocks, file.page_count, &revision.blank_pages.0);
        if let Some(first_error) = built.report.blocking_errors.first() {
            laravel::abort!(409, "{}", first_error.message);
        }

        store_outline(&revision, built.outline).await?;
        update!(revision {
            status: RevisionStatus::Approved,
            approved_by: Some(account.id),
            approved_at: Some(laravel::now()),
            review_note: None,
        })
        .await?;

        Ok(())
    })
    .await
}

async fn store_outline(revision: &GuidelineRevision, outline: Outline) -> laravel::Result<()> {
    let mut section_ids: Vec<i64> = Vec::with_capacity(outline.sections.len());
    for section in outline.sections {
        let created = create!(GuidelineSection {
            revision_id: revision.id,
            parent_id: section.parent.map(|parent| section_ids[parent]),
            position: section.position,
            kind: section.kind,
            title: section.title,
            first_page: section.first_page,
            last_page: section.last_page,
        })
        .await?;
        section_ids.push(created.id);

        let (section_id, block_ids) = (created.id, section.block_ids);
        db::query!("UPDATE guideline_blocks SET section_id = {section_id} WHERE id IN ({...block_ids})")
            .update()
            .await?;
    }

    let chunks: Vec<ChunkRow> = outline
        .chunks
        .into_iter()
        .zip(0..)
        .map(|(chunk, position)| ChunkRow::new(chunk, position, revision.id, &section_ids))
        .collect();
    for chunks in chunks.chunks(500) {
        db::query!(
            "INSERT INTO guideline_chunks \
             (revision_id, section_id, position, heading, content, first_page, last_page, source_block_ids) \
             VALUES {...chunks(revision_id, section_id, position, heading, content, first_page, last_page, source_block_ids)}"
        )
        .insert()
        .await?;
    }
    Ok(())
}

struct ChunkRow {
    revision_id: i64,
    section_id: i64,
    position: i32,
    heading: String,
    content: String,
    first_page: i32,
    last_page: i32,
    source_block_ids: BlockIdList,
}

impl ChunkRow {
    fn new(chunk: OutlineChunk, position: i32, revision_id: i64, section_ids: &[i64]) -> Self {
        Self {
            revision_id,
            section_id: section_ids[chunk.section],
            position,
            heading: chunk.heading,
            content: chunk.content,
            first_page: chunk.first_page,
            last_page: chunk.last_page,
            source_block_ids: BlockIdList(chunk.source_block_ids),
        }
    }
}

/// Back to a draft, to correct something. Its sections and chunks will be made again.
pub async fn reopen(revision: &GuidelineRevision, account: &Account, note: Option<String>) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if revision.status != RevisionStatus::Approved {
            laravel::abort!(409, "Only an approved revision can be reopened. Reload the page.");
        }
        if revision.publish_requested_at.is_some() {
            laravel::abort!(409, "This revision is currently being published.");
        }
        let revision_id = revision.id;
        db::query!("UPDATE guideline_blocks SET section_id = NULL WHERE revision_id = {revision_id}")
            .update()
            .await?;
        GuidelineSection::query()
            .filter(GuidelineSection::revision_id.eq(revision_id))
            .delete()
            .await?;
        let trimmed_note = note.map(|n| n.trim().to_owned()).filter(|n| !n.is_empty());
        let has_note = trimmed_note.is_some();
        update!(revision {
            status: RevisionStatus::Draft,
            approved_by: None,
            approved_at: None,
            publish_requested_at: None,
            publish_error: None,
            review_note: trimmed_note,
            review_requested_by: has_note.then_some(account.id),
            review_requested_at: has_note.then(laravel::now),
        })
        .await?;

        Ok(())
    })
    .await
}

/// Publishes in the background: an approved revision, or an archived one to go back to.
pub async fn request(revision: &GuidelineRevision, account: &Account) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if !matches!(revision.status, RevisionStatus::Approved | RevisionStatus::Archived) {
            laravel::abort!(409, "Only an approved or archived revision can be published.");
        }
        if revision.publish_requested_at.is_some() {
            return Ok(());
        }
        update!(revision {
            publish_requested_at: Some(laravel::now()),
            publish_error: None,
            published_by: Some(account.id),
        })
        .await?;
        PublishGuideline {
            revision_id: revision.id,
        }
        .dispatch()
        .await?;

        Ok(())
    })
    .await
}

/// Embeds a few more of the revision's chunks, then publishes it once none is left. Returns whether
/// there is nothing more to do.
pub async fn advance(revision_id: i64) -> laravel::Result<bool> {
    let revision = GuidelineRevision::find(revision_id).await?;
    if revision.is_none_or(|revision| revision.publish_requested_at.is_none()) {
        return Ok(true);
    }
    if embed_some(revision_id).await? > 0 {
        return Ok(false);
    }

    db::transaction(async |_| {
        let mut revision = lock(revision_id).await?;
        // Reopened meanwhile.
        if revision.publish_requested_at.is_none() {
            return Ok(());
        }
        let published = GuidelineRevision::query()
            .filter(
                GuidelineRevision::guideline_id.eq(revision.guideline_id)
                    & GuidelineRevision::status.eq(RevisionStatus::Published),
            )
            .first()
            .await?;
        if let Some(mut previous) = published {
            update!(previous {
                status: RevisionStatus::Archived
            })
            .await?;
        }
        update!(revision {
            status: RevisionStatus::Published,
            published_at: Some(laravel::now()),
            publish_requested_at: None,
        })
        .await?;

        Ok(())
    })
    .await?;
    Ok(true)
}

pub async fn give_up(revision_id: i64) -> laravel::Result<()> {
    if let Some(mut revision) = GuidelineRevision::find(revision_id).await?
        && revision.publish_requested_at.is_some()
    {
        update!(revision {
            publish_requested_at: None,
            publish_error: Some("The embedding model could not be reached or gave a wrong reply.".to_owned()),
        })
        .await?;
    }
    Ok(())
}

/// Takes the guideline out of search. Nothing is deleted: the revision can be published again.
pub async fn archive(revision: &GuidelineRevision) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut revision = lock(revision.id).await?;
        if revision.status != RevisionStatus::Published {
            laravel::abort!(409, "This revision is not published. Reload the page.");
        }
        update!(revision {
            status: RevisionStatus::Archived
        })
        .await?;

        Ok(())
    })
    .await
}

/// Embeds a few of the revision's chunks that the current model hasn't embedded yet, and returns
/// how many there were.
pub async fn embed_some(revision_id: i64) -> laravel::Result<usize> {
    let model = laravel::config().section::<Ai>().embeddings_model.clone();
    let chunks = GuidelineChunk::query()
        .filter(
            GuidelineChunk::revision_id.eq(revision_id)
                & (GuidelineChunk::embedding_model.is_null() | GuidelineChunk::embedding_model.ne(model.as_str())),
        )
        .order_by(GuidelineChunk::position.asc())
        .limit(CHUNKS_PER_REQUEST)
        .get()
        .await?;
    if chunks.is_empty() {
        return Ok(0);
    }

    let revision = GuidelineRevision::find(revision_id).await?.or_abort(404)?;
    let guideline = Guideline::find(revision.guideline_id).await?.or_abort(404)?;
    for (chunk, embedding) in chunks.iter().zip(ai::embed_chunks(&guideline, &chunks).await?) {
        let id = chunk.id;
        db::query!("UPDATE guideline_chunks SET embedding = {embedding}::text::vector, embedding_model = {model} WHERE id = {id}")
            .update()
            .await?;
    }
    Ok(chunks.len())
}

/// Locks the guideline before the revision, so that only one of its revisions changes state at once.
async fn lock(revision_id: i64) -> laravel::Result<GuidelineRevision> {
    let revision = GuidelineRevision::find(revision_id).await?.or_abort(404)?;
    Guideline::query()
        .filter(Guideline::id.eq(revision.guideline_id))
        .lock_for_update()
        .first()
        .await?;
    GuidelineRevision::query()
        .filter(GuidelineRevision::id.eq(revision_id))
        .lock_for_update()
        .first()
        .await?
        .or_abort(404)
}
