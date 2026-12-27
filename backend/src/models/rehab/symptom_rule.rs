use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{Doctor, Patient};

/// Grades a symptom, for one patient or for everyone.
#[model]
pub struct SymptomRule {
    pub id: Uuid,
    pub version_no: i32,
    pub code: String,
    pub label: String,
    pub severity: String,
    pub measure: Option<String>,
    pub min_value: Option<i16>,
    pub max_value: Option<i16>,
    pub patient_id: Option<Uuid>,
    #[default]
    pub is_fixed: bool,
    pub approved_by: Option<i64>,
    pub approved_at: Option<Timestamp>,

    #[belongs_to]
    pub patient: BelongsTo<Option<Patient>>,
    #[belongs_to(foreign_key = "approved_by", owner_key = "account_id")]
    pub approver: BelongsTo<Option<Doctor>>,
}
