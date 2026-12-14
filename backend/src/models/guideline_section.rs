use laravel::db;
use laravel::model::model;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

/// A heading of a revision and what is under it. Reviewers claim top-level sections; a claim only
/// tells others who is working there, while `GuidelineBlock::lock_version` is what stops lost edits.
#[model]
pub struct GuidelineSection {
    pub id: i64,
    pub revision_id: i64,
    pub parent_id: Option<i64>,
    pub position: i32,
    pub kind: SectionKind,
    /// What the section is for, however its heading is worded. Reviewers may leave it out.
    pub role: Option<SectionRole>,
    /// As printed: `III`, `5.7`, `b`.
    pub number: Option<String>,
    pub title: String,
    pub first_page: i32,
    pub last_page: i32,
    pub claimed_by: Option<i64>,
    pub claim_expires_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

/// Only articles (one disease or one technique) and what is under them answer questions; the decree,
/// the editors and the table of contents are front matter.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SectionKind {
    FrontMatter,
    Article,
    Section,
    References,
    Appendix,
}

/// The sections of Bộ Y tế's outlines: 3109/QĐ-BYT and 54/QĐ-BYT (2014), and 3023/QĐ-BYT (2023).
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SectionRole {
    Overview,
    Diagnosis,
    Treatment,
    FollowUp,
    Indications,
    Contraindications,
    Precautions,
    Preparation,
    Steps,
    Monitoring,
    Complications,
}

/// `[x1, y1, x2, y2]`, as fractions of the page.
#[derive(Clone, Copy, Debug, PartialEq, Serialize, Deserialize, db::Json)]
pub struct BoundingBox(pub [f32; 4]);

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum BlockKind {
    Title,
    Text,
    List,
    Table,
    Image,
    Equation,
    Index,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum BlockStatus {
    Pending,
    Approved,
    Excluded,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum StitchMode {
    Auto,
    Merge,
    Split,
}

impl StitchMode {
    pub fn to_db(self) -> Option<bool> {
        match self {
            Self::Auto => None,
            Self::Merge => Some(true),
            Self::Split => Some(false),
        }
    }

    pub fn from_db(value: Option<bool>) -> Self {
        match value {
            None => Self::Auto,
            Some(true) => Self::Merge,
            Some(false) => Self::Split,
        }
    }
}

/// A paragraph, table or image as laid out on the page. The Studio picks the `id`, so sending a
/// block twice can't create it twice.
#[model]
pub struct GuidelineBlock {
    pub id: Uuid,
    pub revision_id: i64,
    pub section_id: Option<i64>,
    pub page: i32,
    pub position: i32,
    pub kind: BlockKind,
    pub bbox: BoundingBox,
    /// What the extractor read. Never changes.
    pub raw_markdown: String,
    pub markdown: String,
    #[default]
    pub status: BlockStatus,
    /// `None` = auto stitch heuristic, `Some(true)` = force merge with previous, `Some(false)` = force split.
    pub continues_previous: Option<bool>,
    /// Grows by one with every change; a write based on an older version is refused.
    #[default]
    pub lock_version: i32,
    pub edited_by: Option<i64>,
    pub reviewed_by: Option<i64>,
    pub reviewed_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[model]
pub struct GuidelineBlockEdit {
    pub id: i64,
    pub block_id: Uuid,
    pub actor_id: Option<i64>,
    pub lock_version: i32,
    pub markdown_before: String,
    pub markdown_after: String,
    pub status_before: BlockStatus,
    pub status_after: BlockStatus,
    #[default]
    pub created_at: Timestamp,
}

/// JSON-stored list of `GuidelineBlock` UUIDs that contributed to a chunk.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, db::Json)]
pub struct BlockIdList(pub Vec<Uuid>);

/// A passage search can find: a short section whole, or a piece of a longer one. Its `embedding` and
/// `search` columns are only ever used in SQL (see `services::guideline_search`).
#[model]
pub struct GuidelineChunk {
    pub id: i64,
    pub revision_id: i64,
    pub section_id: i64,
    pub position: i32,
    /// The headings above the text, joined: `Bại não > II. Chẩn đoán`.
    pub heading: String,
    pub content: String,
    pub first_page: i32,
    pub last_page: i32,
    /// The model that made the embedding; vectors of two models can't be compared.
    pub embedding_model: Option<String>,
    #[default]
    pub source_block_ids: BlockIdList,
}

/// Soft page-range claim so multiple editors in Prelude Studio can coordinate on the same draft PDF.
#[model]
pub struct GuidelinePageClaim {
    pub id: i64,
    pub revision_id: i64,
    pub user_id: i64,
    pub first_page: i32,
    pub last_page: i32,
    pub expires_at: Timestamp,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}
