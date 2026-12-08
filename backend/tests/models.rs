//! Writes a row to every table through its model and reads relationships back, so a model that
//! drifts from its migration fails here.

use app::models::*;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;

#[laravel::test]
async fn staff_profiles_share_their_account_key(_app: Application) -> laravel::Result<()> {
    let manager = Account::factory().create().await?;
    create!(Manager { account_id: manager.id }).await?;
    let therapist = therapist().await?;

    let mut staffed = Account::factory().create().await?;
    update!(staffed {
        manager_id: Some(manager.id)
    })
    .await?;
    let staffed = Account::query().with(Account::manager).find_or_fail(staffed.id).await?;
    let therapist = Therapist::query()
        .with(Therapist::account)
        .find_or_fail(therapist)
        .await?;

    assert_eq!(staffed.status, AccountStatus::Active);
    assert_eq!(staffed.manager.as_ref().map(|m| m.account_id), Some(manager.id));
    assert_eq!(therapist.therapy_type, TherapyType::Occupational);
    assert_eq!(therapist.account.id, therapist.account_id);

    Ok(())
}

#[laravel::test]
async fn patient_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let receptionist = receptionist().await?;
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
    assert_eq!(patient.creator.account_id, receptionist);
    assert_eq!(
        patient.national_id_enc.as_deref().map(String::as_str),
        Some("001099012345")
    );

    let caregiver = caregiver().await?;
    let term = create!(Term {
        purpose_code: "data_processing",
        version: "1.0",
        is_required: true,
        content: "…",
        effective_from: Date::constant(2026, 1, 1),
    })
    .await?;
    create!(PatientConsent {
        patient_id: patient.id,
        term_id: term.id,
        decision: ConsentDecision::Accepted,
        method: ConsentMethod::Paper,
    })
    .await?;
    create!(CaregiverConsent {
        caregiver_id: caregiver,
        term_id: term.id,
        decision: ConsentDecision::Withdrawn,
        method: ConsentMethod::App,
    })
    .await?;
    let invite = create!(InviteCode {
        patient_id: patient.id,
        code: "AB12CD34",
        expires_at: laravel::now().plus(1.days()),
    })
    .await?;
    let link = create!(CaregiverLink {
        patient_id: patient.id,
        caregiver_id: caregiver,
        invite_code_id: invite.id,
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
        .with((CaregiverLink::caregiver, CaregiverLink::invite_code))
        .find_or_fail(link.id)
        .await?;
    assert_eq!(link.caregiver.account_id, caregiver);

    Ok(())
}

#[laravel::test]
async fn clinical_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let therapist = therapist().await?;
    let receptionist = receptionist().await?;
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
        stage: RehabStage::Subacute,
        stage_source: StageSource::Manual,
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
    create!(FollowUpVisit {
        patient_id: patient,
        doctor_id: doctor,
        receptionist_id: receptionist,
        scheduled_at: laravel::now().plus(7.days()),
        status: VisitStatus::Scheduled,
    })
    .await?;

    let assignment = Assignment::query()
        .with((Assignment::doctor, Assignment::therapist))
        .find_or_fail(assignment.id)
        .await?;
    assert!(assignment.doctor.is_none());
    assert_eq!(
        assignment.therapist.as_ref().map(|t| t.therapy_type),
        Some(TherapyType::Occupational)
    );

    Ok(())
}

#[laravel::test]
async fn rehab_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let therapist = therapist().await?;
    let caregiver = caregiver().await?;
    let episode = episode(patient(receptionist().await?).await?).await?;
    let (roadmap, version) = roadmap(episode, doctor).await?;

    let exercise = create!(RehabExercise {
        roadmap_version_id: version,
        name: "Sit to stand",
        instructions: "…",
        frequency: "3x/day",
    })
    .await?;
    let session = create!(ExerciseSession {
        rehab_exercise_id: exercise.id,
        caregiver_id: caregiver,
        result: SessionResult::Partial,
    })
    .await?;
    create!(SymptomReport {
        session_id: session.id,
        symptoms: "Dizzy",
        severity: Severity::Moderate,
    })
    .await?;
    create!(Proposal {
        roadmap_id: roadmap,
        therapist_id: therapist,
        doctor_id: doctor,
        target_stage: RehabStage::Chronic,
        reason: "…",
        status: ProposalStatus::Pending,
    })
    .await?;

    let version = RoadmapVersion::query()
        .with(RoadmapVersion::approver)
        .find_or_fail(version)
        .await?;
    let session = ExerciseSession::query()
        .with((ExerciseSession::patient, ExerciseSession::caregiver))
        .find_or_fail(session.id)
        .await?;
    assert_eq!(version.approver.as_ref().map(|d| d.account_id), Some(doctor));
    assert!(session.patient.is_none());
    assert_eq!(session.caregiver.as_ref().map(|c| c.account_id), Some(caregiver));

    Ok(())
}

#[laravel::test]
async fn knowledge_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let curator = curator().await?;
    let doctor = doctor().await?;
    let episode = episode(patient(receptionist().await?).await?).await?;
    let (_, version) = roadmap(episode, doctor).await?;
    let item = create!(RoadmapItem {
        roadmap_version_id: version,
        title: "Walk",
        content: "…",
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
    let level = create!(ViewLevel {
        code: "basic",
        name: "Basic",
        rank: 1_i16,
    })
    .await?;
    let section = create!(DocumentSection {
        document_id: document.id,
        view_level_id: level.id,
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
        curator_status: CuratorStatus::Corrected,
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
    assert_eq!(citation.section.view_level_id, level.id);

    Ok(())
}

#[laravel::test]
async fn activity_tables_round_trip(_app: Application) -> laravel::Result<()> {
    let doctor = doctor().await?;
    let patient = patient(receptionist().await?).await?;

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
    let episode = episode(patient(receptionist().await?).await?).await?;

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
        license_no: format!("BS-{}", account.id),
        max_patients: 20,
    })
    .await?;

    Ok(account.id)
}

async fn therapist() -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    create!(Therapist {
        account_id: account.id,
        therapy_type: TherapyType::Occupational,
        max_patients: 10,
    })
    .await?;

    Ok(account.id)
}

async fn receptionist() -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    create!(Receptionist { account_id: account.id }).await?;

    Ok(account.id)
}

async fn curator() -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    create!(Curator { account_id: account.id }).await?;

    Ok(account.id)
}

async fn caregiver() -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    create!(Caregiver { account_id: account.id }).await?;

    Ok(account.id)
}

async fn patient(receptionist: i64) -> laravel::Result<Uuid> {
    let patient = create!(Patient {
        account_id: Account::factory().create().await?.id,
        created_by: receptionist,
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

/// A roadmap and its first version, approved by `doctor`.
async fn roadmap(episode: Uuid, doctor: i64) -> laravel::Result<(Uuid, Uuid)> {
    let roadmap = create!(Roadmap {
        episode_id: episode,
        phase: RoadmapPhase::Outpatient,
        status: RoadmapStatus::Active,
    })
    .await?;
    let version = create!(RoadmapVersion {
        roadmap_id: roadmap.id,
        version_no: 1,
        status: RoadmapVersionStatus::Approved,
        approved_by: doctor,
        approved_at: laravel::now(),
    })
    .await?;

    Ok((roadmap.id, version.id))
}
