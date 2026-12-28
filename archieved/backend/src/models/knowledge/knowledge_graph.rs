use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde_json::Value;

use crate::models::{Account, Doctor, DocumentSection};

/// A concept in the knowledge graph.
#[model]
pub struct KnowledgeNode {
    pub id: Uuid,
    pub label: String,
    pub name: String,
    pub props: Value,
    #[default]
    pub created_at: Timestamp,
}

/// A section that mentions a concept.
#[model]
pub struct KnowledgeNodeSection {
    pub id: Uuid,
    pub node_id: Uuid,
    pub section_id: Uuid,

    #[belongs_to]
    pub node: BelongsTo<KnowledgeNode>,
    #[belongs_to]
    pub section: BelongsTo<DocumentSection>,
}

/// A relation between two concepts, and the section that states it.
#[model]
pub struct KnowledgeEdge {
    pub id: Uuid,
    pub from_node_id: Uuid,
    pub to_node_id: Uuid,
    #[column("type")]
    pub kind: String,
    pub section_id: Uuid,
    #[default]
    pub status: String,
    #[default]
    pub is_safety: bool,
    pub reviewed_by: Option<i64>,
    pub reviewed_at: Option<Timestamp>,
    pub safety_approved_by: Option<i64>,
    pub safety_approved_at: Option<Timestamp>,
    #[default]
    pub created_at: Timestamp,

    #[belongs_to]
    pub from_node: BelongsTo<KnowledgeNode>,
    #[belongs_to]
    pub to_node: BelongsTo<KnowledgeNode>,
    #[belongs_to]
    pub section: BelongsTo<DocumentSection>,
    #[belongs_to(foreign_key = "reviewed_by")]
    pub reviewer: BelongsTo<Option<Account>>,
    #[belongs_to(foreign_key = "safety_approved_by", owner_key = "account_id")]
    pub safety_approver: BelongsTo<Option<Doctor>>,
}
