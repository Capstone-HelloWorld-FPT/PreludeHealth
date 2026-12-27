use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::civil::Date;

use crate::models::ClinicalRecord;

/// A physical condition or contraindication found in an examination.
#[model]
pub struct ClinicalFinding {
    pub id: Uuid,
    pub clinical_record_id: Uuid,
    pub factor_code: String,
    pub body_region: Option<String>,
    pub value: String,
    pub grade: Option<i16>,
    pub examined_on: Date,

    #[belongs_to]
    pub clinical_record: BelongsTo<ClinicalRecord>,
}
