use std::collections::{HashMap, HashSet};

use laravel::db;
use laravel::http::Created;
use laravel::model::create;
use laravel::prelude::*;
use laravel::time::civil::Date;
use laravel::validation::invalid;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{Guideline, GuidelineKind, GuidelinePolicy, GuidelineRelation, RelationKind, User};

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
    draft: Option<DraftProgress>,
}

/// The guideline's open revision, and how far its review has come.
#[derive(Serialize, db::FromRow)]
struct DraftProgress {
    #[serde(skip)]
    guideline_id: i64,
    revision_id: i64,
    /// Excluded blocks don't count: there is nothing left to do about them.
    blocks: i64,
    approved: i64,
}

#[laravel::input]
#[validate(authorize(GuidelinePolicy::create))]
pub struct StoreGuideline {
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

    let today = laravel::time::today();
    let in_force: HashSet<i64> = Guideline::in_force_on(today)
        .await?
        .into_iter()
        .map(|guideline| guideline.id)
        .collect();
    let mut drafts: HashMap<i64, DraftProgress> = db::query!(
        "SELECT r.guideline_id, r.id AS revision_id, \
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
    let guidelines: Vec<GuidelineDetails> = Guideline::query()
        .order_by(Guideline::issued_on.desc())
        .order_by(Guideline::id.desc())
        .get()
        .await?
        .into_iter()
        .map(|guideline| GuidelineDetails {
            validity: if in_force.contains(&guideline.id) {
                Validity::InForce
            } else if guideline.effective_on > today {
                Validity::Upcoming
            } else {
                Validity::Replaced
            },
            draft: drafts.remove(&guideline.id),
            guideline,
        })
        .collect();

    Ok(Json(json!({ "guidelines": guidelines })))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(input): Valid<StoreGuideline>,
) -> laravel::Result<Created<Value>> {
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
        for &target_id in &input.replaces {
            create!(GuidelineRelation {
                guideline_id: guideline.id,
                target_id,
                kind: RelationKind::Replaces,
            })
            .await?;
        }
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
