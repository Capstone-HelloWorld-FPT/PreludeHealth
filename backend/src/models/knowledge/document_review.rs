use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Account, Document, DocumentSection};

/// A document that replaces all or part of an older one.
#[model]
pub struct DocumentReplacement {
    pub id: Uuid,
    pub document_id: Uuid,
    pub replaced_document_id: Uuid,
    pub scope: String,
    pub clause: Option<String>,

    #[belongs_to]
    pub document: BelongsTo<Document>,
    #[belongs_to]
    pub replaced_document: BelongsTo<Document>,
}

/// The text read from one page of a document.
#[model]
pub struct DocumentPage {
    pub id: Uuid,
    pub document_id: Uuid,
    pub page_no: i32,
    pub status: String,
    pub char_count: i32,
    pub confidence: Option<i16>,
    pub content: String,
    pub edited_by: Option<i64>,
    pub edited_at: Option<Timestamp>,

    #[belongs_to]
    pub document: BelongsTo<Document>,
    #[belongs_to(foreign_key = "edited_by")]
    pub editor: BelongsTo<Option<Account>>,
}

#[model]
pub struct DocumentErrorReport {
    pub id: Uuid,
    pub document_id: Uuid,
    pub section_id: Option<Uuid>,
    pub reported_by: i64,
    pub reason: String,
    pub status: String,
    pub reply: Option<String>,
    pub handled_by: Option<i64>,
    #[default]
    pub created_at: Timestamp,
    pub resolved_at: Option<Timestamp>,

    #[belongs_to]
    pub document: BelongsTo<Document>,
    #[belongs_to]
    pub section: BelongsTo<Option<DocumentSection>>,
    #[belongs_to(foreign_key = "reported_by")]
    pub reporter: BelongsTo<Account>,
    #[belongs_to(foreign_key = "handled_by")]
    pub handler: BelongsTo<Option<Account>>,
}
