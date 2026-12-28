use std::collections::{HashMap, HashSet};

use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::storage;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use laravel::validation::invalid;
use serde::Serialize;
use serde_json::{Value, json};

use crate::config::filesystems::PRIVATE_DISK;
use crate::models::{
    Account, Guideline, GuidelineFile, GuidelineKind, GuidelinePolicy, GuidelineRelation, GuidelineRevision, PageList,
    RelationKind, RevisionStatus,
};
use crate::services::guideline_drafts;

#[derive(Serialize)]
#[serde(rename_all = "snake_case")]
enum Validity {
    Upcoming,
    InForce,
    Replaced,
}

#[derive(Serialize)]
struct GuidelineDetails {
    #[serde(flatten)]
    guideline: Guideline,
    validity: Validity,
    /// The guidelines it replaces.
    replaces: Vec<i64>,
    /// The guidelines it amends.
    amends: Vec<i64>,
    draft: Option<DraftProgress>,
    /// Whether search finds it, once it is in force.
    published: bool,
    /// The id of the currently published revision, if any (for forking a new draft in Studio).
    published_revision_id: Option<i64>,
}

/// A revision that wasn't discarded, for the guideline's own page.
#[derive(Serialize, db::FromRow)]
struct RevisionDetails {
    id: i64,
    guideline_file_id: i64,
    number: i32,
    status: RevisionStatus,
    created_at: Timestamp,
    created_by: Option<String>,
    submitted_at: Option<Timestamp>,
    submitted_by: Option<String>,
    review_note: Option<String>,
    review_requested_at: Option<Timestamp>,
    review_requested_by: Option<String>,
    blank_pages: PageList,
    approved_at: Option<Timestamp>,
    approved_by: Option<String>,
    published_at: Option<Timestamp>,
    /// Being prepared for search, in the background.
    publishing: bool,
    publish_error: Option<String>,
    chunks: i64,
    embedded_chunks: i64,
}

/// The guideline's open revision, and how far its review has come.
#[derive(Serialize, db::FromRow)]
struct DraftProgress {
    #[serde(skip)]
    guideline_id: i64,
    revision_id: i64,
    /// `draft`, `in_review`, or `approved`.
    status: RevisionStatus,
    /// Excluded blocks don't count: there is nothing left to do about them.
    blocks: i64,
    approved: i64,
    has_review_note: bool,
    submitted_at: Option<Timestamp>,
    publishing: bool,
}

#[laravel::input]
#[validate(authenticated)]
pub struct SaveGuideline {
    #[validate(required, max_length(50))]
    pub document_number: String,
    #[validate(required, max_length(500))]
    pub title: String,
    #[validate(required)]
    pub kind: GuidelineKind,
    #[validate(required)]
    pub issued_on: Date,
    /// The issue date when left out, as most decrees take effect once signed.
    #[validate(after_or_equal(issued_on))]
    pub effective_on: Option<Date>,
    #[serde(default)]
    #[validate(bail, max_items(20), distinct, each(exists(Guideline::id)))]
    pub replaces: Vec<i64>,
    #[serde(default)]
    #[validate(bail, max_items(20), distinct, each(exists(Guideline::id)))]
    pub amends: Vec<i64>,
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::view_any, ()).await?;

    let guidelines = Guideline::query()
        .order_by(Guideline::issued_on.desc())
        .order_by(Guideline::id.desc())
        .get()
        .await?;
    let guidelines = with_details(guidelines).await?;

    Ok(Json(json!({ "guidelines": guidelines })))
}

async fn with_details(guidelines: Vec<Guideline>) -> laravel::Result<Vec<GuidelineDetails>> {
    let today = laravel::time::today();
    let in_force: HashSet<i64> = Guideline::in_force_on(today)
        .await?
        .into_iter()
        .map(|guideline| guideline.id)
        .collect();
    let mut drafts: HashMap<i64, DraftProgress> = db::query!(
        "SELECT r.guideline_id, r.id AS revision_id, r.status, \
         count(b.id) FILTER (WHERE b.status <> 'excluded') AS blocks, \
         count(b.id) FILTER (WHERE b.status = 'approved') AS approved, \
         r.review_note IS NOT NULL AS has_review_note, \
         r.submitted_at, \
         r.publish_requested_at IS NOT NULL AS publishing \
         FROM guideline_revisions r LEFT JOIN guideline_blocks b ON b.revision_id = r.id \
         WHERE r.status IN ('draft', 'in_review', 'approved') GROUP BY r.id"
    )
    .select_as::<DraftProgress>()
    .await?
    .into_iter()
    .map(|draft| (draft.guideline_id, draft))
    .collect();
    let published: HashMap<i64, i64> = GuidelineRevision::query()
        .filter(GuidelineRevision::status.eq(RevisionStatus::Published))
        .get()
        .await?
        .into_iter()
        .map(|revision| (revision.guideline_id, revision.id))
        .collect();
    let mut replaces: HashMap<i64, Vec<i64>> = HashMap::new();
    let mut amends: HashMap<i64, Vec<i64>> = HashMap::new();
    for relation in GuidelineRelation::query().get().await? {
        match relation.kind {
            RelationKind::Replaces => replaces
                .entry(relation.guideline_id)
                .or_default()
                .push(relation.target_id),
            RelationKind::Amends => amends
                .entry(relation.guideline_id)
                .or_default()
                .push(relation.target_id),
        }
    }

    Ok(guidelines
        .into_iter()
        .map(|guideline| GuidelineDetails {
            validity: if in_force.contains(&guideline.id) {
                Validity::InForce
            } else if guideline.effective_on > today {
                Validity::Upcoming
            } else {
                Validity::Replaced
            },
            replaces: replaces.remove(&guideline.id).unwrap_or_default(),
            amends: amends.remove(&guideline.id).unwrap_or_default(),
            draft: drafts.remove(&guideline.id),
            published: published.contains_key(&guideline.id),
            published_revision_id: published.get(&guideline.id).copied(),
            guideline,
        })
        .collect())
}

pub async fn show(
    Authenticated(account): Authenticated<Account>,
    guideline: Guideline,
) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::view_any, ()).await?;

    let id = guideline.id;
    let revisions = db::query!(
        "SELECT r.id, r.guideline_file_id, r.number, r.status, r.created_at, \
         r.submitted_at, r.review_note, r.review_requested_at, r.blank_pages, \
         r.approved_at, r.published_at, r.publish_error, \
         r.publish_requested_at IS NOT NULL AS publishing, \
         nullif(concat_ws(' ', creator.first_name, creator.middle_name, creator.last_name), '') AS created_by, \
         nullif(concat_ws(' ', submitter.first_name, submitter.middle_name, submitter.last_name), '') AS submitted_by, \
         nullif(concat_ws(' ', requester.first_name, requester.middle_name, requester.last_name), '') AS review_requested_by, \
         nullif(concat_ws(' ', approver.first_name, approver.middle_name, approver.last_name), '') AS approved_by, \
         (SELECT count(*) FROM guideline_chunks c WHERE c.revision_id = r.id) AS chunks, \
         (SELECT count(c.embedding) FROM guideline_chunks c WHERE c.revision_id = r.id) AS embedded_chunks \
         FROM guideline_revisions r \
         LEFT JOIN accounts creator ON creator.id = r.created_by \
         LEFT JOIN accounts submitter ON submitter.id = r.submitted_by \
         LEFT JOIN accounts requester ON requester.id = r.review_requested_by \
         LEFT JOIN accounts approver ON approver.id = r.approved_by \
         WHERE r.guideline_id = {id} AND r.status <> 'discarded' ORDER BY r.number DESC"
    )
    .select_as::<RevisionDetails>()
    .await?;
    let guideline = with_details(vec![guideline]).await?.pop().or_abort(404)?;

    Ok(Json(json!({ "guideline": guideline, "revisions": revisions })))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<SaveGuideline>,
) -> laravel::Result<Created<Value>> {
    account.authorize(GuidelinePolicy::create, ()).await?;

    let Some(document_number) = Guideline::normalize_number(&input.document_number) else {
        invalid!(document_number => "Enter the decree's number, such as 3109/QĐ-BYT.");
    };

    if input.amends.iter().any(|target| input.replaces.contains(target)) {
        invalid!(amends => "A guideline can't both replace and amend the same decree.");
    }

    let created = db::transaction(async |_| {
        let guideline = create!(Guideline {
            document_number,
            title: Guideline::normalize_text(&input.title),
            kind: input.kind,
            issued_on: input.issued_on,
            effective_on: input.effective_on.unwrap_or(input.issued_on),
            created_by: Some(account.id),
        })
        .await?;
        save_relations(guideline.id, RelationKind::Replaces, &input.replaces).await?;
        save_relations(guideline.id, RelationKind::Amends, &input.amends).await?;
        Ok(guideline)
    })
    .await;

    match created {
        Ok(guideline) => Ok(Created(json!({ "guideline": guideline }))),
        // Two admins may add the same decree at once, so the database has the last word.
        Err(error) if db::is_unique_violation(&error) => {
            invalid!(document_number => "This decree has already been added for that year.");
        }
        Err(error) => Err(error),
    }
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    mut guideline: Guideline,
    Valid(input): Valid<SaveGuideline>,
) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::edit, ()).await?;

    let Some(document_number) = Guideline::normalize_number(&input.document_number) else {
        invalid!(document_number => "Enter the decree's number, such as 3109/QĐ-BYT.");
    };
    if input.replaces.contains(&guideline.id) {
        invalid!(replaces => "A guideline can't replace itself.");
    }
    if input.amends.contains(&guideline.id) {
        invalid!(amends => "A guideline can't amend itself.");
    }
    if input.amends.iter().any(|target| input.replaces.contains(target)) {
        invalid!(amends => "A guideline can't both replace and amend the same decree.");
    }

    let updated = db::transaction(async |_| {
        update!(guideline {
            document_number,
            title: Guideline::normalize_text(&input.title),
            kind: input.kind,
            issued_on: input.issued_on,
            effective_on: input.effective_on.unwrap_or(input.issued_on),
        })
        .await?;
        GuidelineRelation::query()
            .filter(GuidelineRelation::guideline_id.eq(guideline.id))
            .delete()
            .await?;
        save_relations(guideline.id, RelationKind::Replaces, &input.replaces).await?;
        save_relations(guideline.id, RelationKind::Amends, &input.amends).await?;
        Ok(guideline)
    })
    .await;

    match updated {
        Ok(guideline) => Ok(Json(json!({ "guideline": guideline }))),
        Err(error) if db::is_unique_violation(&error) => {
            invalid!(document_number => "This decree has already been added for that year.");
        }
        Err(error) => Err(error),
    }
}

async fn save_relations(guideline_id: i64, kind: RelationKind, targets: &[i64]) -> laravel::Result<()> {
    for &target_id in targets {
        create!(GuidelineRelation {
            guideline_id,
            target_id,
            kind,
        })
        .await?;
    }
    Ok(())
}

/// For guidelines added by mistake. One with a draft or a published past is kept: discard the draft
/// or archive it instead.
pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    guideline: Guideline,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::create, ()).await?;

    let files = db::transaction(async |_| {
        let guideline = Guideline::query()
            .filter(Guideline::id.eq(guideline.id))
            .lock_for_update()
            .first()
            .await?
            .or_abort(404)?;
        let in_use = GuidelineRevision::query()
            .filter(
                GuidelineRevision::guideline_id.eq(guideline.id)
                    & GuidelineRevision::status.ne(RevisionStatus::Discarded),
            )
            .exists()
            .await?;
        if in_use {
            laravel::abort!(
                409,
                "{} has a draft or was published, so it can't be deleted.",
                guideline.document_number
            );
        }
        let replaced = GuidelineRelation::query()
            .filter(GuidelineRelation::target_id.eq(guideline.id))
            .exists()
            .await?;
        if replaced {
            laravel::abort!(
                409,
                "Another guideline replaces {}. Edit that one first.",
                guideline.document_number
            );
        }

        GuidelineRevision::query()
            .filter(GuidelineRevision::guideline_id.eq(guideline.id))
            .delete()
            .await?;
        let files = GuidelineFile::query()
            .filter(GuidelineFile::guideline_id.eq(guideline.id))
            .get()
            .await?;
        GuidelineFile::query()
            .filter(GuidelineFile::guideline_id.eq(guideline.id))
            .delete()
            .await?;
        guideline.delete().await?;
        Ok(files)
    })
    .await?;

    let disk = storage::disk(PRIVATE_DISK)?;
    for file in files {
        disk.delete(&guideline_drafts::file_path(&file.sha256)).await?;
    }
    Ok(NoContent)
}
