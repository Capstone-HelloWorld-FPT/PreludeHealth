use std::collections::HashSet;

use laravel::auth::{Access, policy};
use laravel::db;
use laravel::model::{Faker, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::{Date, date};
use serde::{Deserialize, Serialize};

use unicode_normalization::UnicodeNormalization;

use crate::models::Account;
use crate::services::guidelines::fix_glyphs;
use crate::services::permissions::{self, Permission};

/// A Bộ Y tế decree and the guideline it issues, whichever PDFs it circulates as. Unique by
/// `document_number` and the year of `issued_on`.
#[model]
pub struct Guideline {
    pub id: i64,
    /// Always in the form [`Guideline::normalize_number`] returns.
    pub document_number: String,
    pub title: String,
    pub issued_on: Date,
    pub effective_on: Date,
    pub kind: GuidelineKind,
    pub created_by: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

/// What the decree issues: a guideline for treating diseases, or for carrying out techniques.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum GuidelineKind {
    Treatment,
    Procedure,
}

impl Guideline {
    /// Guidelines in force on `day`: effective, and not yet replaced by one that is. A replacement
    /// may be issued long before it takes effect, and until then the old guideline still applies.
    pub async fn in_force_on(day: Date) -> laravel::Result<Vec<Self>> {
        let effective = Self::query().filter(Self::effective_on.le(day)).get().await?;
        let ids: Vec<i64> = effective.iter().map(|guideline| guideline.id).collect();
        let replaced: HashSet<i64> = GuidelineRelation::query()
            .filter(GuidelineRelation::kind.eq(RelationKind::Replaces) & GuidelineRelation::guideline_id.is_in(ids))
            .get()
            .await?
            .into_iter()
            .map(|relation| relation.target_id)
            .collect();

        Ok(effective
            .into_iter()
            .filter(|guideline| !replaced.contains(&guideline.id))
            .collect())
    }

    /// `Số: 3109 /qđ-byt` → `3109/QĐ-BYT`, so that one decree typed two ways is found to be the same.
    /// `None` for anything but a Bộ Y tế decree's number.
    pub fn normalize_number(number: &str) -> Option<String> {
        let number: String = number.split_whitespace().collect::<String>().to_uppercase();
        let number = number.trim_start_matches("SỐ").trim_start_matches(':');
        let (digits, symbol) = number.split_once('/')?;
        // PDFs and keyboards often give Ð (U+00D0, Icelandic eth) or a bare D for Đ (U+0110)...
        if !matches!(symbol, "QĐ-BYT" | "Q\u{d0}-BYT" | "QD-BYT") {
            return None;
        }
        // Nghị định 30/2020/NĐ-CP writes numbers below 10 with a zero, which many sites drop...
        match digits.parse::<u32>() {
            Ok(digits) if digits > 0 => Some(format!("{digits:02}/QĐ-BYT")),
            _ => None,
        }
    }

    /// One spelling of every letter, as the database requires: macOS and some PDFs store accents
    /// apart from their letters, and legacy fonts give "ƣ" for "ư".
    pub fn normalize_text(text: &str) -> String {
        fix_glyphs(text.trim()).nfc().collect()
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RelationKind {
    Replaces,
    Amends,
}

/// `guideline_id` replaces or amends `target_id`. The target needs no file: a decree nobody will
/// import still has to be known as replaced.
#[model]
pub struct GuidelineRelation {
    pub id: i64,
    pub guideline_id: i64,
    pub target_id: i64,
    pub kind: RelationKind,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

/// One PDF of a guideline, stored on the private disk under its hash.
#[model]
pub struct GuidelineFile {
    pub id: i64,
    pub guideline_id: i64,
    pub sha256: String,
    pub original_name: String,
    pub size_bytes: i64,
    pub page_count: i32,
    pub uploaded_by: Option<i64>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

/// A guideline has at most one open revision (draft or approved) and one published revision.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RevisionStatus {
    Draft,
    InReview,
    Approved,
    Published,
    Archived,
    Discarded,
}

/// JSON-stored list of intentionally blank PDF pages (`[1, 2]`).
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, db::Json)]
pub struct PageList(pub Vec<i32>);

/// One extraction of a file, and the review of what it found.
#[model]
pub struct GuidelineRevision {
    pub id: i64,
    pub guideline_id: i64,
    pub guideline_file_id: i64,
    pub number: i32,
    #[default]
    pub status: RevisionStatus,
    pub import_key: Uuid,
    pub engine: String,
    pub engine_version: Option<String>,
    pub created_by: Option<i64>,
    pub submitted_by: Option<i64>,
    pub submitted_at: Option<Timestamp>,
    pub review_note: Option<String>,
    pub review_requested_by: Option<i64>,
    pub review_requested_at: Option<Timestamp>,
    #[default]
    pub blank_pages: PageList,
    pub approved_by: Option<i64>,
    pub approved_at: Option<Timestamp>,
    /// Set while a queued job prepares the revision for search.
    pub publish_requested_at: Option<Timestamp>,
    /// Why the last attempt to publish failed.
    pub publish_error: Option<String>,
    pub published_by: Option<i64>,
    pub published_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

pub struct GuidelinePolicy;

#[policy]
impl GuidelinePolicy {
    pub async fn create(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesImport],
            "You do not have permission to import guidelines.",
        )
        .await
    }

    pub async fn edit(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesEdit],
            "You do not have permission to edit guidelines.",
        )
        .await
    }

    /// Anyone who may review may approve their own edits too.
    pub async fn review(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesReview],
            "You do not have permission to approve guideline content.",
        )
        .await
    }

    pub async fn publish(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesPublish],
            "You do not have permission to publish guidelines.",
        )
        .await
    }

    pub async fn archive(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesArchive],
            "You do not have permission to withdraw guidelines.",
        )
        .await
    }

    pub async fn ask(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesAsk],
            "You do not have permission to ask the guidelines.",
        )
        .await
    }

    /// The decrees are public, so whoever is shown a passage may open its PDF.
    pub async fn view_file(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesView, Permission::GuidelinesAsk],
            "You do not have permission to view guidelines.",
        )
        .await
    }

    pub async fn view_any(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::GuidelinesView],
            "You do not have permission to view guidelines.",
        )
        .await
    }
}

#[factory(Guideline)]
pub struct GuidelineFactory;

impl GuidelineFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Guideline> {
        create!(Guideline {
            document_number: format!("{}/QĐ-BYT", fake.unique().number(10..10_000)),
            title: "Hướng dẫn phục hồi chức năng",
            issued_on: date(2014, 8, 19),
            effective_on: date(2014, 8, 19),
            kind: GuidelineKind::Treatment,
        })
    }
}
