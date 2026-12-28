//! Examination versions that a decision about the clinical stage creates or changes. Recording an examination itself
//! belongs to BE-20.

use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::{Date, Time};
use serde::Serialize;

use crate::models::{
    Account, AffectedSide, ClinicalFinding, ClinicalRecord, ClinicalStage, ClinicalStageStatus, Condition, StageSource,
    StrokeType, TimeStage,
};
use crate::services::care_access::Actor;
use crate::services::cases::Case;
use crate::services::clinic_time;
use crate::services::notify::{self, notice};
use crate::services::people::{AccountRef, People};
use crate::services::refusal::Refusal;
use crate::services::roadmaps::changes;

#[derive(Serialize)]
pub struct ExaminationView {
    id: Uuid,
    episode_id: Uuid,
    visit_id: Option<Uuid>,
    version_no: i32,
    is_stroke: bool,
    diagnosis: String,
    onset_at: Option<Timestamp>,
    onset_estimated: bool,
    stroke_type: Option<StrokeType>,
    affected_side: Option<AffectedSide>,
    is_new_stroke_suspected: bool,
    clinical_stage: Option<ClinicalStage>,
    nihss: Option<i16>,
    mrs: Option<i16>,
    findings: Vec<FindingView>,
    time_stage: Option<TimeStage>,
    time_stage_source: Option<StageSource>,
    clinical_stage_status: Option<ClinicalStageStatus>,
    stage_reason: Option<String>,
    outpatient_fitness: Option<FitnessView>,
    recorded_by: AccountRef,
    recorded_at: Timestamp,
}

#[derive(Serialize)]
struct FindingView {
    factor_code: String,
    answer: String,
    body_region: Option<String>,
    grade: Option<i16>,
    examined_on: Date,
}

#[derive(Serialize)]
struct FitnessView {
    is_fit: bool,
    reason: String,
    comorbidities: Vec<String>,
    current_medicines: Vec<String>,
    discharge_paper_file_id: Option<Uuid>,
    no_discharge_paper_reason: Option<String>,
    decided_by: AccountRef,
    decided_at: Timestamp,
    discharge_paper_issuer: Option<String>,
    discharge_paper_date: Option<Date>,
}

pub async fn view(record: ClinicalRecord) -> laravel::Result<ExaminationView> {
    let condition = condition_of(record.id).await?;
    let findings = findings_of(record.id).await?;
    let recorded_by = People::load([record.created_by], [])
        .await?
        .account(record.created_by)?;
    let onset_at = record
        .onset_date
        .map(|date| clinic_time::at(date, record.onset_time.unwrap_or(Time::midnight())))
        .transpose()?;
    // One thing on each line...
    let lines = |text: Option<&String>| text.map_or_else(Vec::new, |it| it.lines().map(str::to_owned).collect());
    let outpatient_fitness = record.is_outpatient_fit.map(|is_fit| FitnessView {
        is_fit,
        reason: record.outpatient_fit_reason.clone().unwrap_or_default(),
        comorbidities: lines(record.comorbidities.as_ref()),
        current_medicines: lines(record.current_medicines.as_ref()),
        discharge_paper_file_id: record.discharge_paper_file_id,
        no_discharge_paper_reason: record.discharge_paper_missing_reason.clone(),
        decided_by: recorded_by.clone(),
        decided_at: record.updated_at,
        discharge_paper_issuer: record.discharge_paper_issuer.clone(),
        discharge_paper_date: record.discharge_paper_date,
    });

    Ok(ExaminationView {
        id: record.id,
        episode_id: record.episode_id,
        visit_id: record.visit_id,
        version_no: record.version_no,
        is_stroke: record.is_stroke,
        diagnosis: record.diagnosis,
        onset_at,
        onset_estimated: record.onset_estimated,
        stroke_type: record.stroke_type,
        affected_side: record.affected_side,
        is_new_stroke_suspected: record.is_new_stroke_suspected,
        clinical_stage: condition.as_ref().and_then(|it| it.clinical_stage),
        nihss: condition.as_ref().and_then(|it| it.nihss),
        mrs: condition.as_ref().and_then(|it| it.mrs),
        findings: findings
            .into_iter()
            .map(|it| FindingView {
                factor_code: it.factor_code,
                answer: it.value,
                body_region: it.body_region,
                grade: it.grade,
                examined_on: it.examined_on,
            })
            .collect(),
        time_stage: condition.as_ref().and_then(|it| it.stage),
        time_stage_source: condition.as_ref().and_then(|it| it.stage_source),
        clinical_stage_status: condition.as_ref().and_then(|it| it.clinical_stage_status),
        stage_reason: condition.and_then(|it| it.clinical_stage_note.or(it.override_reason)),
        outpatient_fitness,
        recorded_by,
        recorded_at: record.updated_at,
    })
}

/// The stage the main doctor confirmed last.
pub async fn confirmed_stage(episode_id: Uuid) -> laravel::Result<Option<ClinicalStage>> {
    let condition = Condition::query()
        .filter(Condition::episode_id.eq(episode_id) & Condition::clinical_stage.is_not_null())
        .filter(Condition::clinical_stage_status.eq(ClinicalStageStatus::Confirmed))
        .order_by(Condition::recorded_at.desc())
        .first()
        .await?;

    Ok(condition.and_then(|it| it.clinical_stage))
}

async fn latest_record(episode_id: Uuid) -> laravel::Result<Option<ClinicalRecord>> {
    ClinicalRecord::query()
        .filter(ClinicalRecord::episode_id.eq(episode_id))
        .order_by(ClinicalRecord::version_no.desc())
        .first()
        .await
}

async fn condition_of(record_id: Uuid) -> laravel::Result<Option<Condition>> {
    Condition::query()
        .filter(Condition::clinical_record_id.eq(record_id))
        .order_by(Condition::recorded_at.desc())
        .first()
        .await
}

async fn findings_of(record_id: Uuid) -> laravel::Result<Vec<ClinicalFinding>> {
    ClinicalFinding::query()
        .filter(ClinicalFinding::clinical_record_id.eq(record_id))
        .order_by(ClinicalFinding::factor_code.asc())
        .get()
        .await
}

/// A new version that differs from the latest one only in its stage. Findings keep the day they were examined on.
/// Joins the caller's transaction.
pub async fn store_stage(
    account: &Account,
    actor: Actor,
    case: &Case,
    stage: ClinicalStage,
    note: Option<String>,
) -> laravel::Result<Uuid> {
    let latest = latest_record(case.episode.id)
        .await?
        .ok_or_else(|| Refusal::new("missing_data", "The patient hasn't been examined yet."))?;
    let copied_from = latest.id;
    let condition = condition_of(copied_from).await?;
    let onset_date = latest.onset_date;
    let record = create!(ClinicalRecord {
        episode_id: latest.episode_id,
        diagnosis: latest.diagnosis,
        stroke_type: latest.stroke_type,
        affected_side: latest.affected_side,
        onset_date: latest.onset_date,
        onset_time: latest.onset_time,
        onset_estimated: latest.onset_estimated,
        medical_history: latest.medical_history,
        created_by: account.id,
        version_no: latest.version_no + 1,
        is_stroke: latest.is_stroke,
        is_new_stroke_suspected: latest.is_new_stroke_suspected,
        is_outpatient_fit: latest.is_outpatient_fit,
        outpatient_fit_reason: latest.outpatient_fit_reason,
        comorbidities: latest.comorbidities,
        current_medicines: latest.current_medicines,
        discharge_paper_file_id: latest.discharge_paper_file_id,
        discharge_paper_issuer: latest.discharge_paper_issuer,
        discharge_paper_date: latest.discharge_paper_date,
        discharge_paper_missing_reason: latest.discharge_paper_missing_reason,
    })
    .await?;
    for finding in findings_of(copied_from).await? {
        create!(ClinicalFinding {
            clinical_record_id: record.id,
            factor_code: finding.factor_code,
            body_region: finding.body_region,
            value: finding.value,
            grade: finding.grade,
            examined_on: finding.examined_on,
        })
        .await?;
    }

    // Barthel and FIM stay with the assessment that measured them...
    let time_stage = match (condition.as_ref().and_then(|it| it.stage_source), onset_date) {
        (Some(StageSource::Auto), Some(onset)) => Some(time_stage(onset, clinic_time::today())),
        _ => condition.as_ref().and_then(|it| it.stage),
    };
    create!(Condition {
        episode_id: case.episode.id,
        clinical_record_id: record.id,
        nihss: condition.as_ref().and_then(|it| it.nihss),
        mrs: condition.as_ref().and_then(|it| it.mrs),
        stage: time_stage,
        stage_source: condition.as_ref().and_then(|it| it.stage_source),
        override_reason: condition.and_then(|it| it.override_reason),
        created_by: account.id,
        clinical_stage: stage,
        clinical_stage_status: ClinicalStageStatus::Confirmed,
        clinical_stage_note: note,
        confirmed_by: account.id,
    })
    .await?;
    after_new_stage(account, actor, case, record.id).await?;

    Ok(record.id)
}

/// Only used for an examination that already counted its stage from the onset, so the first day has passed or is
/// today: the exact hour matters only within the first 24 hours.
fn time_stage(onset: Date, today: Date) -> TimeStage {
    if onset >= today {
        TimeStage::Hyperacute
    } else if onset.plus(3.months()) >= today {
        TimeStage::EarlyRecovery
    } else if onset.plus(6.months()) >= today {
        TimeStage::LateRecovery
    } else {
        TimeStage::Chronic
    }
}

/// The main doctor confirms or rejects the stage a covering doctor entered.
pub async fn decide_stage(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    record_id: Uuid,
    decision: (bool, Option<String>),
) -> laravel::Result<ClinicalRecord> {
    let (is_confirmed, note) = decision;
    let wanted = if is_confirmed {
        ClinicalStageStatus::Confirmed
    } else {
        ClinicalStageStatus::Rejected
    };

    Box::pin(db::transaction(async |_| {
        case.lock().await?;
        let record = ClinicalRecord::find_or_fail(record_id).await?;
        let condition = condition_of(record_id).await?;
        let is_latest = latest_record(case.episode.id)
            .await?
            .is_some_and(|it| it.id == record_id);
        let Some(mut condition) = condition.filter(|it| is_latest && it.clinical_stage_status.is_some()) else {
            return Err(Refusal::new("wrong_state", "This examination has no proposed stage to decide.").into());
        };
        if condition.clinical_stage_status == Some(wanted) {
            return Ok(record);
        }
        if condition.clinical_stage_status != Some(ClinicalStageStatus::Proposed) {
            return Err(Refusal::new("wrong_state", "This stage is already decided.").into());
        }

        update!(condition {
            clinical_stage_status: wanted,
            confirmed_by: account.id,
            clinical_stage_note: note,
        })
        .await?;
        if is_confirmed {
            after_new_stage(account, actor, case, record_id).await?;
        } else {
            log(account, actor, case, "STAGE_CHANGE_REJECTED", record_id).await?;
        }
        let news = notice(
            "examination.stage_decided",
            "Bác sĩ chính đã xem giai đoạn",
            "Giai đoạn bạn đề nghị đã có quyết định. Mở ứng dụng để xem.",
        );
        notify::account(record.created_by, &news).await?;

        Ok(record)
    }))
    .await
}

/// The roadmap rests on the stage, so the exercises are checked again and the doctor has to look at it.
async fn after_new_stage(account: &Account, actor: Actor, case: &Case, record_id: Uuid) -> laravel::Result<()> {
    log(account, actor, case, "STAGE_CHANGED", record_id).await?;
    changes::recheck(case.episode.id).await?;
    changes::ask_for_review(case.episode.id, "Giai đoạn lâm sàng đã đổi").await?;

    let news = notice(
        "examination.stage_changed",
        "Giai đoạn đã đổi",
        "Bác sĩ chính đã đổi giai đoạn của một người bệnh. Mở ứng dụng để xem.",
    );
    notify::accounts(case.therapist_ids().await?, &news).await
}

async fn log(account: &Account, actor: Actor, case: &Case, action: &str, record_id: Uuid) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("clinical_record", record_id)
        .record()
        .await
}
