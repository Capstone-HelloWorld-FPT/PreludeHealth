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
    Guideline, GuidelineFile, GuidelineKind, GuidelinePolicy, GuidelineRelation, GuidelineRevision, RelationKind,
    RevisionStatus, User,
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
    draft: Option<DraftProgress>,
    /// Whether search finds it, once it is in force.
    published: bool,
}

/// A revision that wasn't discarded, for the guideline's own page.
#[derive(Serialize, db::FromRow)]
struct RevisionDetails {
    id: i64,
    number: i32,
    status: RevisionStatus,
    created_at: Timestamp,
    created_by: Option<String>,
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
    /// `draft`, or `approved` once its review is closed.
    status: RevisionStatus,
    /// Excluded blocks don't count: there is nothing left to do about them.
    blocks: i64,
    approved: i64,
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
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Json<Value>> {
    user.authorize(GuidelinePolicy::view_any, ()).await?;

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
         count(b.id) FILTER (WHERE b.status = 'approved') AS approved \
         FROM guideline_revisions r LEFT JOIN guideline_blocks b ON b.revision_id = r.id \
         WHERE r.status IN ('draft', 'approved') GROUP BY r.id"
    )
    .select_as::<DraftProgress>()
    .await?
    .into_iter()
    .map(|draft| (draft.guideline_id, draft))
    .collect();
    let published: HashSet<i64> = GuidelineRevision::query()
        .filter(GuidelineRevision::status.eq(RevisionStatus::Published))
        .get()
        .await?
        .into_iter()
        .map(|revision| revision.guideline_id)
        .collect();
    let mut replaces: HashMap<i64, Vec<i64>> = HashMap::new();
    for relation in GuidelineRelation::query()
        .filter(GuidelineRelation::kind.eq(RelationKind::Replaces))
        .get()
        .await?
    {
        replaces
            .entry(relation.guideline_id)
            .or_default()
            .push(relation.target_id);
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
            draft: drafts.remove(&guideline.id),
            published: published.contains(&guideline.id),
            guideline,
        })
        .collect())
}

pub async fn show(Authenticated(user): Authenticated<User>, guideline: Guideline) -> laravel::Result<Json<Value>> {
    user.authorize(GuidelinePolicy::view_any, ()).await?;

    let id = guideline.id;
    let revisions = db::query!(
        "SELECT r.id, r.number, r.status, r.created_at, r.approved_at, r.published_at, r.publish_error, \
         r.publish_requested_at IS NOT NULL AS publishing, \
         concat_ws(' ', creator.first_name, creator.middle_name, creator.last_name) AS created_by, \
         concat_ws(' ', approver.first_name, approver.middle_name, approver.last_name) AS approved_by, \
         (SELECT count(*) FROM guideline_chunks c WHERE c.revision_id = r.id) AS chunks, \
         (SELECT count(c.embedding) FROM guideline_chunks c WHERE c.revision_id = r.id) AS embedded_chunks \
         FROM guideline_revisions r \
         LEFT JOIN users creator ON creator.id = r.created_by \
         LEFT JOIN users approver ON approver.id = r.approved_by \
         WHERE r.guideline_id = {id} AND r.status <> 'discarded' ORDER BY r.number DESC"
    )
    .select_as::<RevisionDetails>()
    .await?;
    let guideline = with_details(vec![guideline]).await?.pop().or_abort(404)?;

    Ok(Json(json!({ "guideline": guideline, "revisions": revisions })))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<SaveGuideline>,
) -> laravel::Result<Created<Value>> {
    user.authorize(GuidelinePolicy::create, ()).await?;

    let Some(document_number) = Guideline::normalize_number(&input.document_number) else {
        invalid!(document_number => "Enter the decree's number, such as 3109/QĐ-BYT.");
    };

    let created = db::transaction(async |_| {
        let guideline = create!(Guideline {
            document_number,
            title: Guideline::normalize_text(&input.title),
            kind: input.kind,
            issued_on: input.issued_on,
            effective_on: input.effective_on.unwrap_or(input.issued_on),
            created_by: Some(user.id),
        })
        .await?;
        replace_all(guideline.id, &input.replaces).await?;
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
    Authenticated(user): Authenticated<User>,
    mut guideline: Guideline,
    Valid(input): Valid<SaveGuideline>,
) -> laravel::Result<Json<Value>> {
    user.authorize(GuidelinePolicy::edit, ()).await?;

    let Some(document_number) = Guideline::normalize_number(&input.document_number) else {
        invalid!(document_number => "Enter the decree's number, such as 3109/QĐ-BYT.");
    };
    if input.replaces.contains(&guideline.id) {
        invalid!(replaces => "A guideline can't replace itself.");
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
            .filter(
                GuidelineRelation::guideline_id.eq(guideline.id) & GuidelineRelation::kind.eq(RelationKind::Replaces),
            )
            .delete()
            .await?;
        replace_all(guideline.id, &input.replaces).await?;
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

async fn replace_all(guideline_id: i64, targets: &[i64]) -> laravel::Result<()> {
    for &target_id in targets {
        create!(GuidelineRelation {
            guideline_id,
            target_id,
            kind: RelationKind::Replaces,
        })
        .await?;
    }
    Ok(())
}

/// For guidelines added by mistake. One with a draft or a published past is kept: discard the draft
/// or archive it instead.
pub async fn destroy(Authenticated(user): Authenticated<User>, guideline: Guideline) -> laravel::Result<NoContent> {
    user.authorize(GuidelinePolicy::create, ()).await?;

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
