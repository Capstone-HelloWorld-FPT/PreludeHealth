use app::models::{AccessLog, Account, Representative, TreatmentConsent};
use app::port::decision_makers::DecisionMaker;
use app::port::exercise_fit::FitGroup;
use app::port::treatment_consents::TreatmentConsents;
use app::services::permissions::Permission;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{Uuid, uuid7};
use serde_json::{Value, json};

use crate::support::{Answer, Clinic, Treated, doctor, staff, technique};

fn by_code(case: &Treated, decision: &str) -> Value {
    json!({
        "client_key": uuid7(),
        "explained_by_id": case.doctor.id,
        "decision": decision,
        "method": "otp",
        "otp": "123456",
    })
}

async fn record(clinic: &Clinic, who: &Account, version: Uuid, body: Value) -> laravel::Result<Answer> {
    clinic
        .post(
            who,
            &format!("/api/roadmap-versions/{version}/treatment-consents"),
            body,
        )
        .await
}

async fn is_agreed(app: &Application, version: Uuid) -> laravel::Result<bool> {
    app.resolve::<dyn TreatmentConsents>().await.is_agreed(version).await
}

#[laravel::test]
async fn the_latest_decision_counts_and_a_no_blocks_the_roadmap(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let receptionist = staff(&[Permission::PatientsTreatmentConsentsRecord]).await?;
    let sit = technique("Tập ngồi").await?;
    clinic
        .consents
        .signing_codes
        .set(vec![(case.patient.id, "123456".to_owned())]);
    let version = case.approved(&clinic, &[sit]).await?;
    assert!(!is_agreed(&app, version).await?);

    for (decision, expected) in [("refused", false), ("agreed", true), ("withdrawn", false)] {
        let body = by_code(&case, decision);
        let answer = record(&clinic, &receptionist, version, body.clone()).await?.ok();
        let again = record(&clinic, &receptionist, version, body).await?.ok();

        assert_eq!(answer, again);
        assert_eq!(answer["treatment_consent"]["decided_by_kind"], "patient");
        assert_eq!(answer["treatment_consent"]["decided_by_name"], "An Trần");
        assert_eq!(is_agreed(&app, version).await?, expected);
        app.travel(1.minute());
    }

    assert_eq!(TreatmentConsent::query().count().await?, 3);
    let logged = AccessLog::query()
        .filter(AccessLog::action.eq("TREATMENT_CONSENT_RECORDED"))
        .count()
        .await?;
    assert_eq!(logged, 3);

    Ok(())
}

#[laravel::test]
async fn a_new_version_asks_again_only_when_it_adds_a_technique_or_a_risk(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let (sit, stand) = (technique("Tập ngồi").await?, technique("Tập đứng").await?);
    clinic
        .consents
        .signing_codes
        .set(vec![(case.patient.id, "123456".to_owned())]);
    let first = case.approved(&clinic, &[sit, stand]).await?;
    record(&clinic, &case.doctor, first, by_code(&case, "agreed"))
        .await?
        .ok();

    let fewer = case.approved(&clinic, &[sit]).await?;
    assert!(is_agreed(&app, fewer).await?);

    let more = case.approved(&clinic, &[sit, stand]).await?;
    assert!(!is_agreed(&app, more).await?);
    app.travel(1.minute());
    record(&clinic, &case.doctor, more, by_code(&case, "agreed"))
        .await?
        .ok();

    // The same exercises, but one of them now needs caution...
    clinic.group(&[(sit, FitGroup::Suitable), (stand, FitGroup::Caution)]);
    let riskier = case.draft(&[sit, stand]).await?;
    let mut item = case.item(riskier, stand).await?;
    update!(item {
        safety_note: "Có người đỡ"
    })
    .await?;
    case.approve(&clinic, riskier).await?;
    assert!(!is_agreed(&app, riskier).await?);
    app.travel(1.minute());
    record(&clinic, &case.doctor, riskier, by_code(&case, "agreed"))
        .await?
        .ok();

    // ...and one of them may now be done at home.
    let at_home = case.draft(&[sit]).await?;
    let mut item = case.item(at_home, sit).await?;
    update!(item {
        is_home: true,
        home_days: "1",
        home_times_per_day: 1_i16,
    })
    .await?;
    case.approve(&clinic, at_home).await?;
    assert!(!is_agreed(&app, at_home).await?);

    Ok(())
}

#[laravel::test]
async fn a_decision_needs_an_approved_roadmap_the_main_doctor_and_a_signature(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    let draft = case.draft(&[sit]).await?;
    record(&clinic, &case.doctor, draft, by_code(&case, "agreed"))
        .await?
        .conflict("roadmap_not_approved");
    clinic.group(&[(sit, FitGroup::Suitable)]);
    case.approve(&clinic, draft).await?;

    record(&clinic, &case.doctor, draft, by_code(&case, "agreed"))
        .await?
        .refused(422);
    let mut paper = by_code(&case, "agreed");
    paper["method"] = json!("paper");
    record(&clinic, &case.doctor, draft, paper.clone()).await?.refused(422);
    let file = uuid7();
    clinic.files.usable.set(vec![file]);
    paper["explained_by_id"] = json!(doctor().await?.id);
    record(&clinic, &case.doctor, draft, paper).await?.refused(422);
    record(&clinic, &case.account, draft, by_code(&case, "agreed"))
        .await?
        .refused(403);
    assert_eq!(TreatmentConsent::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn whoever_decides_for_the_patient_is_stored_by_name(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let head = doctor().await?;
    clinic.appoint_head(&head);
    let version = case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    clinic
        .consents
        .signing_codes
        .set(vec![(case.patient.id, "123456".to_owned())]);
    let representative = create!(Representative {
        patient_id: case.patient.id,
        rep_type: "legal",
        full_name: "Trần Chi",
        created_by: case.doctor.id,
        started_at: laravel::now(),
    })
    .await?;

    for (decision_maker, kind, name) in [
        (
            DecisionMaker::Representative(representative.id),
            "representative",
            "Trần Chi".to_owned(),
        ),
        (
            DecisionMaker::TemporarySigner,
            "temporary_signer",
            "Trần Bình".to_owned(),
        ),
        (DecisionMaker::DepartmentHead, "department_head", head.full_name()),
    ] {
        clinic.decision_makers.decision_maker.set(decision_maker);
        let stored = record(&clinic, &case.doctor, version, by_code(&case, "agreed"))
            .await?
            .ok();
        assert_eq!(stored["treatment_consent"]["decided_by_kind"], kind);
        assert_eq!(stored["treatment_consent"]["decided_by_name"], name);
    }

    Ok(())
}
