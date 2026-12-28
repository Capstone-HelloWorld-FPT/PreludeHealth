//! Writes a row to every table through its model and reads relationships back, so a model that
//! drifts from its migration fails here.

use app::models::*;
use laravel::crypt;
use laravel::db::{
    self,
    sqlx::{AssertSqlSafe, Postgres},
};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;

/// Puts two rows in every table: one with every column filled, then one with only the required ones
/// and the timestamps, which the framework always sets.
/// Constraints between rows and columns are off, as only each column's type matters here.
const FILL_EVERY_TABLE: &str = "
DO $$ DECLARE t text; names text; vals text; BEGIN
SET LOCAL session_replication_role = replica;
ALTER TABLE accounts DROP CONSTRAINT accounts_email_or_phone_check;
ALTER TABLE assignments DROP CONSTRAINT assignments_one_assignee_check;
ALTER TABLE citations DROP CONSTRAINT citations_one_source_check;
DROP INDEX doctors_one_department_head;
CREATE TEMP TABLE enum_columns (tbl text, col text, val text) ON COMMIT DROP;
INSERT INTO enum_columns VALUES
    ('accounts', 'biological_sex', 'female'), ('accounts', 'status', 'active'),
    ('permission_audit_logs', 'action', 'role.created'), ('permission_audit_logs', 'target_type', 'account'),
    ('permission_nodes', 'subject_type', 'account'), ('therapist_skills', 'skill', 'pt'),
    ('access_logs', 'result', 'allowed'), ('assignments', 'assign_role', 'primary'), ('assignments', 'skill', 'pt'),
    ('clinical_records', 'stroke_type', 'ischemic'), ('clinical_records', 'affected_side', 'left'),
    ('conditions', 'stage', 'chronic'), ('conditions', 'stage_source', 'auto'), ('therapy_orders', 'skill', 'pt'),
    ('treatment_episodes', 'status', 'admitted'), ('visits', 'status', 'booked'), ('visits', 'visit_kind', 'review'),
    ('visits', 'patient_choice', 'waiting'), ('visits', 'cancel_reason', 'busy'), ('documents', 'status', 'draft'),
    ('qa_histories', 'detail_level', 'basic'), ('techniques', 'skill', 'pt'), ('caregiver_links', 'status', 'pending'),
    ('consents', 'decision', 'accepted'), ('consents', 'method', 'app'), ('patients', 'profile_status', 'draft'),
    ('patients', 'biological_sex', 'female'), ('exercise_sessions', 'result', 'done'),
    ('symptom_reports', 'severity', 'mild'), ('proposals', 'target_stage', 'spastic'), ('proposals', 'kind', 'clinical_stage'),
    ('proposals', 'changes', '[]'), ('proposals', 'status', 'pending'),
    ('roadmap_versions', 'status', 'draft'), ('roadmap_items', 'label', 'new'),
    ('roadmap_items', 'fit_group', 'caution'), ('roadmap_items', 'origin', 'doctor'),
    ('exercise_locks', 'reason', 'not_yet'), ('conditions', 'clinical_stage', 'flaccid'),
    ('conditions', 'clinical_stage_status', 'proposed'), ('treatment_consents', 'decider_type', 'patient'),
    ('treatment_consents', 'decision', 'agreed'), ('treatment_consents', 'method', 'paper'),
    ('assignment_requests', 'kind', 'change_doctor'), ('assignment_requests', 'status', 'pending'),
    ('therapy_orders', 'kind', 'therapy'), ('therapy_orders', 'status', 'waiting'),
    ('therapy_sessions', 'status', 'booked'), ('therapy_sessions', 'cancel_reason', 'other'),
    ('slot_waitlist_entries', 'kind', 'visit'), ('call_tasks', 'kind', 'rebook'),
    ('access_logs', 'ip_address', '203.0.113.7'), ('refresh_tokens', 'ip_address', '203.0.113.7');
FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'migrations'
    -- Their checks need real values: see guideline_records.rs.
    AND tablename NOT LIKE 'guideline%' LOOP
    FOR n IN 1..2 LOOP
        SELECT string_agg(quote_ident(column_name), ','), string_agg(CASE
            WHEN val IS NOT NULL THEN quote_literal(val)
            WHEN column_name LIKE '%_enc' THEN quote_literal('{encrypted}')
            WHEN data_type = 'uuid' THEN 'gen_random_uuid()'
            WHEN data_type = 'bigint' THEN (n + 1000)::text
            WHEN data_type IN ('integer', 'smallint') THEN n::text
            WHEN data_type = 'boolean' THEN 'true'
            WHEN data_type = 'jsonb' THEN 'jsonb_build_object()'
            WHEN data_type = 'date' OR data_type LIKE 'time%' THEN 'now()'
            WHEN udt_name = 'vector' THEN 'array_fill(0, ARRAY[1536])::vector'
            ELSE quote_literal(left(n || column_name, coalesce(character_maximum_length, 99))) END, ',')
        INTO names, vals
        FROM information_schema.columns LEFT JOIN enum_columns ON tbl = table_name AND col = column_name
        WHERE table_schema = 'public' AND table_name = t AND (n = 1 OR is_nullable = 'NO' OR column_name IN ('created_at', 'updated_at'));
        EXECUTE format('INSERT INTO %I (%s) VALUES (%s)', t, names, vals);
    END LOOP;
END LOOP; END $$";

macro_rules! assert_models_read {
    ($($model:ident),* $(,)?) => {
        $(
            let rows = $model::query().get().await;
            assert!(rows.as_ref().is_ok_and(|rows| rows.len() >= 2), "{}: {:?}", stringify!($model), rows.err());
        )*
    };
}

/// Fails when a model's column is missing, has another type, or may be null where the model says it can't.
#[laravel::test]
async fn every_model_reads_its_table(_app: Application) -> laravel::Result<()> {
    let encrypted = crypt::encrypt_string("secret")?;
    db::default_connection_for::<Postgres>()?
        .query(AssertSqlSafe(FILL_EVERY_TABLE.replace("{encrypted}", &encrypted)))
        .statement()
        .await?;

    assert_models_read! {
        Account, AccountViolation, ClinicSetting, ClinicClosure, HeadDelegation, PermissionAuditLog,
        PermissionNode, PracticeRegistration, PracticeHour, RefreshToken, Role, RoleParent, AccountRole,
        Doctor, Therapist, TherapistSkill, StoredFile, VerificationCode, WorkShift, AccessLog, Alert,
        Complaint, ContactAttempt, DataBreach, Notification, Outage, BackfillEntry, Assignment,
        AssignmentRequest, ClinicalFinding, ClinicalRecord, Condition, DischargeChecklist, EpisodeClosure,
        IncidentReport, TherapyOrder, TherapySession, TreatmentConsent, TreatmentEpisode, TreatmentGoal,
        Visit, Document, DocumentSection, DocumentReplacement, DocumentPage, DocumentErrorReport,
        KnowledgeNode, KnowledgeNodeSection, KnowledgeEdge, QaHistory, Citation, Technique,
        TechniqueCondition, TechniquePrerequisite, TestQuestion, TestResult, UnansweredQuestion,
        CapacityAssessment, CaregiverLink, CaregiverPermission, Term, Consent, DataRequest, EmergencyRecord,
        CallTask, SlotWaitlistEntry, Patient, PatientProfileVersion, Representative, ExerciseSession, SymptomReport, ExerciseLock,
        Proposal, RoadmapVersion, RoadmapItem, SymptomRule,
    }

    Ok(())
}

#[laravel::test]
async fn staff_profiles_share_their_account_key(_app: Application) -> laravel::Result<()> {
    let therapist = therapist().await?;
    for skill in [TherapyType::Physical, TherapyType::Occupational] {
        create!(TherapistSkill {
            therapist_id: therapist,
            skill: skill,
        })
        .await?;
    }

    let account = Account::find_or_fail(therapist).await?;
    let therapist = Therapist::query()
        .with(Therapist::account)
        .find_or_fail(therapist)
        .await?;
    let skills = TherapistSkill::query()
        .filter(TherapistSkill::therapist_id.eq(therapist.account_id))
        .count()
        .await?;

    assert_eq!(account.status, AccountStatus::Active);
    assert_eq!(therapist.account.id, therapist.account_id);
    assert_eq!(skills, 2);

    Ok(())
}

#[laravel::test]
async fn patient_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let receptionist = account().await?;
    let patient = create!(Patient {
        account_id: Account::factory().create().await?.id,
        created_by: receptionist,
        national_id_enc: "001099012345",
        national_id_hash: "a".repeat(64),
        profile_status: ProfileStatus::Active,
    })
    .await?;
    let patient = Patient::query()
        .with((Patient::account, Patient::creator))
        .find_or_fail(patient.id)
        .await?;
    assert_eq!(patient.creator.id, receptionist);
    assert_eq!(
        patient.national_id_enc.as_deref().map(String::as_str),
        Some("001099012345")
    );

    let caregiver = account().await?;
    let term = create!(Term {
        purpose_code: "data_processing",
        version: "1.0",
        is_required: true,
        content: "…",
        effective_from: Date::constant(2026, 1, 1),
    })
    .await?;
    create!(Consent {
        patient_id: patient.id,
        term_id: term.id,
        decision: ConsentDecision::Accepted,
        method: ConsentMethod::Paper,
    })
    .await?;
    create!(Consent {
        account_id: caregiver,
        term_id: term.id,
        decision: ConsentDecision::Withdrawn,
        method: ConsentMethod::App,
    })
    .await?;
    let mut link = create!(CaregiverLink {
        patient_id: patient.id,
        status: CaregiverLinkStatus::Pending,
        code: "AB12CD34",
        code_expires_at: laravel::now().plus(1.days()),
    })
    .await?;
    assert!(link.linked_at.is_none());
    update!(link {
        caregiver_id: Some(caregiver),
        status: CaregiverLinkStatus::Active,
    })
    .await?;
    create!(CaregiverPermission {
        link_id: link.id,
        version_no: 1,
        can_view_roadmap: true,
    })
    .await?;
    let link = CaregiverLink::query()
        .with(CaregiverLink::caregiver)
        .find_or_fail(link.id)
        .await?;
    assert_eq!(link.caregiver.as_ref().map(|c| c.id), Some(caregiver));

    Ok(())
}

#[laravel::test]
async fn clinical_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let therapist = therapist().await?;
    let receptionist = account().await?;
    let patient = patient(receptionist).await?;
    let episode = episode(patient).await?;

    create!(ClinicalRecord {
        episode_id: episode,
        diagnosis: "…",
        stroke_type: StrokeType::Hemorrhagic,
        affected_side: AffectedSide::Bilateral,
        created_by: doctor,
    })
    .await?;
    create!(Condition {
        episode_id: episode,
        nihss: 8_i16,
        stage: TimeStage::LateRecovery,
        stage_source: StageSource::Override,
        created_by: doctor,
    })
    .await?;
    let assignment = create!(Assignment {
        episode_id: episode,
        therapist_id: therapist,
        assign_role: AssignRole::Support,
        created_by: doctor,
    })
    .await?;
    create!(DischargeChecklist {
        episode_id: episode,
        item_code: "home_safety",
    })
    .await?;
    create!(Visit {
        patient_id: patient,
        doctor_id: doctor,
        created_by: receptionist,
        scheduled_at: laravel::now().plus(7.days()),
        visit_kind: VisitKind::FollowUp,
        status: VisitStatus::Booked,
    })
    .await?;

    let assignment = Assignment::query()
        .with((Assignment::doctor, Assignment::therapist))
        .find_or_fail(assignment.id)
        .await?;
    assert!(assignment.doctor.is_none());
    assert_eq!(assignment.therapist.as_ref().map(|t| t.account_id), Some(therapist));

    Ok(())
}

#[laravel::test]
async fn rehab_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let therapist = therapist().await?;
    let caregiver = account().await?;
    let patient = patient(caregiver).await?;
    let episode = episode(patient).await?;
    let version = roadmap_version(episode, doctor).await?;

    let item = create!(RoadmapItem {
        roadmap_version_id: version,
        title: "Sit to stand",
        dose: "…",
        label: RoadmapItemLabel::New,
        sort_order: 1,
        frequency: "3x/day",
        is_home: true,
    })
    .await?;
    let session = create!(ExerciseSession {
        roadmap_item_id: item.id,
        marked_by: caregiver,
        result: SessionResult::Partial,
    })
    .await?;
    create!(SymptomReport {
        patient_id: patient,
        session_id: session.id,
        symptoms: "Dizzy",
        severity: Severity::Moderate,
    })
    .await?;
    create!(Proposal {
        episode_id: episode,
        therapist_id: therapist,
        doctor_id: doctor,
        kind: ProposalKind::ClinicalStage,
        target_stage: ClinicalStage::Integration,
        reason: "…",
        status: ProposalStatus::Pending,
    })
    .await?;

    let version = RoadmapVersion::query()
        .with(RoadmapVersion::approver)
        .find_or_fail(version)
        .await?;
    let session = ExerciseSession::query()
        .with((ExerciseSession::roadmap_item, ExerciseSession::marker))
        .find_or_fail(session.id)
        .await?;
    assert_eq!(version.approver.as_ref().map(|d| d.account_id), Some(doctor));
    assert!(session.roadmap_item.is_home);
    assert_eq!(session.marker.id, caregiver);

    Ok(())
}

#[laravel::test]
async fn knowledge_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let curator = account().await?;
    let doctor = doctor().await?;
    let episode = episode(patient(account().await?).await?).await?;
    let version = roadmap_version(episode, doctor).await?;
    let item = create!(RoadmapItem {
        roadmap_version_id: version,
        title: "Walk",
        dose: "…",
        label: RoadmapItemLabel::New,
        sort_order: 1,
    })
    .await?;

    let document = create!(Document {
        curator_id: curator,
        code: "QD-1234",
        title: "Guideline",
        issued_by: "Bộ Y tế",
        effective_from: Date::constant(2026, 1, 1),
        status: DocumentStatus::Processing,
        file_path: "guidelines/a.pdf",
        file_hash: "b".repeat(64),
    })
    .await?;
    let section = create!(DocumentSection {
        document_id: document.id,
        view_level: "basic",
        heading: "1.",
        content: "…",
        sort_order: 1,
    })
    .await?;
    let question = create!(TestQuestion {
        curator_id: curator,
        question: "?",
        expected_answer: "!",
    })
    .await?;
    create!(TestResult {
        document_id: document.id,
        question_id: question.id,
        passed: true,
        actual_answer: "!",
    })
    .await?;
    let qa = create!(QaHistory {
        account_id: doctor,
        question: "?",
        detail_level: DetailLevel::Detailed,
    })
    .await?;
    create!(Citation {
        section_id: section.id,
        roadmap_item_id: item.id,
        quote: "…",
    })
    .await?;
    let citation = create!(Citation {
        section_id: section.id,
        qa_id: qa.id,
        quote: "…",
    })
    .await?;

    let citation = Citation::query()
        .with((Citation::section, Citation::qa))
        .find_or_fail(citation.id)
        .await?;
    assert_eq!(citation.qa.as_ref().map(|qa| qa.id), Some(qa.id));
    assert_eq!(citation.section.view_level, "basic");

    Ok(())
}

#[laravel::test]
async fn activity_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let patient = patient(account().await?).await?;

    let log = create!(AccessLog {
        account_id: doctor,
        patient_id: patient,
        actor_role: "doctor",
        action: "clinical_record.view",
        result: AccessResult::Allowed,
        ip_address: "203.0.113.7".parse::<std::net::IpAddr>().ok(),
    })
    .await?;
    let notification = create!(Notification {
        account_id: doctor,
        kind: "proposal.created",
        title: "New proposal",
        body: "…",
    })
    .await?;

    let log = AccessLog::find_or_fail(log.id).await?;
    assert_eq!(log.ip_address.map(|ip| ip.to_string()).as_deref(), Some("203.0.113.7"));
    assert_eq!(
        Notification::find_or_fail(notification.id).await?.kind,
        "proposal.created"
    );

    Ok(())
}

#[laravel::test]
async fn an_assignment_needs_exactly_one_assignee(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let therapist = therapist().await?;
    let episode = episode(patient(account().await?).await?).await?;

    let both = create!(Assignment {
        episode_id: episode,
        doctor_id: doctor,
        therapist_id: therapist,
        assign_role: AssignRole::Primary,
        created_by: doctor,
    })
    .await;
    let neither = create!(Assignment {
        episode_id: episode,
        assign_role: AssignRole::Primary,
        created_by: doctor,
    })
    .await;

    assert!(both.is_err());
    assert!(neither.is_err());
    assert_eq!(Assignment::query().count().await?, 0);

    Ok(())
}

async fn doctor() -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    create!(Doctor {
        account_id: account.id,
        max_patients: 20,
    })
    .await?;

    Ok(account.id)
}

async fn therapist() -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    create!(Therapist {
        account_id: account.id,
        max_patients: 10,
    })
    .await?;

    Ok(account.id)
}

async fn account() -> laravel::Result<i64> {
    Ok(Account::factory().create().await?.id)
}

async fn patient(created_by: i64) -> laravel::Result<Uuid> {
    let patient = create!(Patient {
        account_id: Account::factory().create().await?.id,
        created_by: created_by,
        profile_status: ProfileStatus::Draft,
    })
    .await?;

    Ok(patient.id)
}

async fn episode(patient: Uuid) -> laravel::Result<Uuid> {
    let episode = create!(TreatmentEpisode {
        patient_id: patient,
        condition_code: "I63",
        status: EpisodeStatus::Admitted,
        admitted_at: laravel::now(),
    })
    .await?;

    Ok(episode.id)
}

/// The first version of an episode's roadmap, approved by `doctor`.
async fn roadmap_version(episode: Uuid, doctor: i64) -> laravel::Result<Uuid> {
    let record = create!(ClinicalRecord {
        episode_id: episode,
        diagnosis: "…",
        created_by: doctor,
    })
    .await?;
    let version = create!(RoadmapVersion {
        episode_id: episode,
        clinical_record_id: record.id,
        version_no: 1,
        status: RoadmapVersionStatus::Approved,
        approved_by: doctor,
        approved_at: laravel::now(),
    })
    .await?;

    Ok(version.id)
}
