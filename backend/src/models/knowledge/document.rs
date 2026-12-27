use laravel::db::Vector;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Doctor};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum DocumentStatus {
    Draft,
    Processing,
    Published,
    Retired,
}

/// A guideline from the Ministry of Health, as a curator imported it.
#[model]
pub struct Document {
    pub id: Uuid,
    pub curator_id: i64,
    pub code: String,
    pub title: String,
    pub issued_by: String,
    pub effective_from: Date,
    pub expired_at: Option<Timestamp>,
    pub status: DocumentStatus,
    pub file_path: String,
    /// SHA-256 of the file, so the same PDF is never imported twice.
    pub file_hash: String,
    pub issued_on: Option<Date>,
    pub source_url: Option<String>,
    pub later_docs_checked_on: Option<Date>,
    pub later_docs_url: Option<String>,
    pub activated_at: Option<Timestamp>,
    pub suspend_reason: Option<String>,
    pub graph_synced_at: Option<Timestamp>,

    #[belongs_to]
    pub curator: BelongsTo<Account>,
}

#[model]
pub struct DocumentSection {
    pub id: Uuid,
    pub document_id: Uuid,
    pub view_level: String,
    pub heading: String,
    pub content: String,
    pub page_from: Option<i32>,
    pub sort_order: i32,
    #[serde(skip)]
    pub embedding: Option<Vector>,
    pub section_no: Option<String>,
    #[default]
    pub status: String,
    #[default]
    pub is_safety: bool,
    pub reviewed_by: Option<i64>,
    pub reviewed_at: Option<Timestamp>,
    pub safety_approved_by: Option<i64>,
    pub safety_approved_at: Option<Timestamp>,
    pub replaces_section_id: Option<Uuid>,

    #[belongs_to]
    pub document: BelongsTo<Document>,
    #[belongs_to(foreign_key = "reviewed_by")]
    pub reviewer: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "safety_approved_by", owner_key = "account_id")]
    pub safety_approver: BelongsTo<Option<Doctor>>,
    #[belongs_to]
    pub replaces_section: BelongsTo<Option<DocumentSection>>,
}
