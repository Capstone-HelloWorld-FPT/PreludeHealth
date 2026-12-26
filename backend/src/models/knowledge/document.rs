use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::Account;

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

    #[belongs_to]
    pub document: BelongsTo<Document>,
}
