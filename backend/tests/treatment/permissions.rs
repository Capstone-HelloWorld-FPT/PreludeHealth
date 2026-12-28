//! Both layers of access: the permission a role gives, and the relation to this patient.

use app::models::{AccessLog, Account, AccountRole, TherapyType};
use app::testing;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::{Uuid, uuid7};
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, doctor, technique, therapist};

const LISTS: [&str; 4] = [
    "/api/proposals",
    "/api/therapy-orders",
    "/api/assignment-requests",
    "/api/visits?from=2026-01-01&to=2026-01-31",
];

/// Before the account's first request, because what it holds is kept for a while.
async fn without_roles(account: &Account) -> laravel::Result<()> {
    AccountRole::query()
        .filter(AccountRole::account_id.eq(account.id))
        .delete()
        .await?;

    Ok(())
}

async fn denials(account: &Account) -> laravel::Result<u64> {
    AccessLog::query()
        .filter(AccessLog::action.eq("ACCESS_DENIED") & AccessLog::account_id.eq(account.id))
        .count()
        .await
}

fn order() -> Value {
    json!({ "client_key": uuid7(), "kind": "therapy", "skill": "physical", "session_count": 10 })
}

fn proposal(technique: Uuid) -> Value {
    json!({
        "client_key": uuid7(),
        "kind": "roadmap_change",
        "changes": [{ "action": "remove", "technique_id": technique }],
        "reason": "Bài hiện tại quá nhẹ",
    })
}

async fn planned_visit(clinic: &Clinic, case: &Treated) -> laravel::Result<Value> {
    let slot = clinic.open_slot(&case.doctor, 48).await?;

    Ok(json!({
        "client_key": uuid7(),
        "patient_id": case.patient.id,
        "episode_id": case.episode,
        "kind": "follow_up",
        "shift_id": slot.shift_id,
        "starts_at": slot.starts_at,
    }))
}

#[laravel::test]
async fn a_main_doctor_without_the_permission_is_refused(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let draft = case.draft(&[technique("Tập ngồi").await?]).await?;
    let booking = planned_visit(&clinic, &case).await?;
    without_roles(&case.doctor).await?;
    let episode = format!("/api/episodes/{}", case.episode);

    for url in [format!("{episode}/roadmap"), format!("{episode}/roadmap-versions")] {
        clinic.get(&case.doctor, &url).await?.refused(403);
    }
    clinic
        .put(
            &case.doctor,
            &format!("/api/roadmap-versions/{draft}/decision"),
            json!({ "approved": true }),
        )
        .await?
        .refused(403);
    clinic
        .post(&case.doctor, &format!("{episode}/therapy-orders"), order())
        .await?
        .refused(403);
    clinic.post(&case.doctor, "/api/visits", booking).await?.refused(403);
    for list in LISTS {
        clinic.get(&case.doctor, list).await?.refused(403);
    }

    assert_eq!(denials(&case.doctor).await?, 9);

    Ok(())
}

#[laravel::test]
async fn a_therapist_without_the_permission_is_refused(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    case.approved(&clinic, &[sit]).await?;
    let (allowed, refused) = (
        therapist(TherapyType::Physical).await?,
        therapist(TherapyType::Speech).await?,
    );
    case.assign(&allowed, TherapyType::Physical).await?;
    case.assign(&refused, TherapyType::Speech).await?;
    without_roles(&refused).await?;
    let (roadmap, proposals) = (
        format!("/api/episodes/{}/roadmap", case.episode),
        format!("/api/episodes/{}/proposals", case.episode),
    );

    clinic.get(&allowed, &roadmap).await?.ok();
    clinic.post(&allowed, &proposals, proposal(sit)).await?.ok();
    clinic.get(&refused, &roadmap).await?.refused(403);
    clinic.post(&refused, &proposals, proposal(sit)).await?.refused(403);
    clinic.get(&refused, "/api/proposals").await?.refused(403);

    assert_eq!(denials(&refused).await?, 3);

    Ok(())
}

#[laravel::test]
async fn the_permission_alone_opens_nobody_elses_patient(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let version = case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    clinic.set_number("follow_up_tolerance_days", 3);
    let booking = planned_visit(&clinic, &case).await?;
    let visit = clinic.post(&case.doctor, "/api/visits", booking.clone()).await?.ok();
    let visit = format!("/api/visits/{}", visit["visit"]["id"].as_str().unwrap());
    let episode = format!("/api/episodes/{}", case.episode);
    clinic
        .post(&case.doctor, &format!("{episode}/therapy-orders"), order())
        .await?
        .ok();
    let stranger = doctor().await?;

    clinic.get(&stranger, &format!("{episode}/roadmap")).await?.refused(403);
    clinic
        .post(&stranger, &format!("{episode}/therapy-orders"), order())
        .await?
        .refused(403);
    clinic.post(&stranger, "/api/visits", booking).await?.refused(403);
    clinic.get(&stranger, &visit).await?.refused(403);
    let consent = json!({
        "client_key": uuid7(),
        "explained_by_id": case.doctor.id,
        "decision": "agreed",
        "method": "otp",
        "otp": "123456",
    });
    clinic
        .post(
            &stranger,
            &format!("/api/roadmap-versions/{version}/treatment-consents"),
            consent,
        )
        .await?
        .refused(403);

    let orders = clinic.get(&stranger, "/api/therapy-orders").await?.ok();
    assert_eq!(orders["orders"], json!([]));
    let seen = clinic.get(&case.doctor, "/api/therapy-orders").await?.ok();
    assert_eq!(seen["orders"].as_array().unwrap().len(), 1);

    Ok(())
}

const ROOT: &str = "root@prelude.test";

fn app_with_super_admin() -> Application {
    testing::configure().with_env("SUPER_ADMINS", ROOT).create()
}

#[laravel::test(app = app_with_super_admin)]
async fn a_super_admin_reads_no_roadmap_without_treating_the_patient(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let root = create!(Account::factory() { email: ROOT }).await?;
    assert!(root.is_super_admin());

    clinic
        .get(&root, &format!("/api/episodes/{}/roadmap", case.episode))
        .await?
        .refused(403);

    Ok(())
}
