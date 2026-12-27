use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Doctor, DocumentSection, TherapyType};

#[model]
pub struct Technique {
    pub id: Uuid,
    pub code: String,
    pub name: String,
    pub skill: TherapyType,
    pub section_id: Option<Uuid>,
    #[default]
    pub is_active: bool,
    pub approved_by: Option<i64>,
    pub approved_at: Option<Timestamp>,

    #[belongs_to]
    pub section: BelongsTo<Option<DocumentSection>>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
}

/// When a technique is indicated, contraindicated or needs caution.
#[model]
pub struct TechniqueCondition {
    pub id: Uuid,
    pub technique_id: Uuid,
    pub kind: String,
    pub factor_code: String,
    pub operator: String,
    pub threshold: Option<String>,
    #[default]
    pub is_region_bound: bool,
    pub section_id: Option<Uuid>,
    pub approved_by: Option<i64>,

    #[belongs_to]
    pub technique: BelongsTo<Technique>,
    #[belongs_to]
    pub section: BelongsTo<Option<DocumentSection>>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
}

/// A technique the patient must do first.
#[model]
pub struct TechniquePrerequisite {
    pub id: Uuid,
    pub technique_id: Uuid,
    pub requires_technique_id: Uuid,

    #[belongs_to]
    pub technique: BelongsTo<Technique>,
    #[belongs_to]
    pub requires_technique: BelongsTo<Technique>,
}
