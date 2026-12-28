use app::models::{AccessLog, Account, DataBreach, TherapyType};
use app::services::data_breaches::remind;
use laravel::db;
use laravel::prelude::*;
use laravel::str::uuid7;
use laravel::testing::prelude::*;
use serde_json::{Value, json};

use crate::support::{Clinic, doctor, person, staff, therapist};

fn report(is_attack: bool) -> Value {
    json!({
        "client_key": uuid7(),
        "detected_at": laravel::now().timestamp(),
        "is_attack": is_attack,
        "data_kinds": "Tên, số điện thoại",
        "affected_count": 12,
        "consequences": null,
        "actions_taken": "Đã khóa tài khoản",
    })
}

async fn admin_and_head(clinic: &Clinic) -> laravel::Result<(Account, Account)> {
    let head = doctor().await?;
    clinic.appoint_head(&head);

    Ok((staff("admin").await?, head))
}

#[laravel::test]
async fn any_staff_member_reports_a_leak_and_admins_and_the_head_hear_at_once(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let (admin, head) = admin_and_head(&clinic).await?;
    let receptionist = staff("receptionist").await?;
    let body = report(false);

    let first = clinic
        .post(&receptionist, "/api/data-breaches", body.clone())
        .await?
        .ok();
    let again = clinic.post(&receptionist, "/api/data-breaches", body).await?.ok();

    assert_eq!(first["breach"]["id"], again["breach"]["id"]);
    assert_eq!(first["breach"]["reported_by"]["id"], receptionist.id);
    assert_eq!(first["breach"]["attack_due_at"], Value::Null);
    assert_eq!(DataBreach::query().count().await?, 1);
    for account in [&admin, &head] {
        assert_eq!(clinic.told(account), ["data_breach.reported"]);
    }
    assert!(
        AccessLog::query()
            .filter(AccessLog::action.eq("DATA_BREACH_RECORDED"))
            .exists()
            .await?
    );

    for account in [
        doctor().await?,
        therapist(TherapyType::Physical).await?,
        staff("curator").await?,
    ] {
        clinic.post(&account, "/api/data-breaches", report(true)).await?.ok();
    }
    clinic
        .post(&person().await?, "/api/data-breaches", report(true))
        .await?
        .refused(403);
    clinic.get(&receptionist, "/api/data-breaches").await?.refused(403);
    clinic.get(&admin, "/api/data-breaches").await?.ok();

    Ok(())
}

#[laravel::test]
async fn deadlines_run_from_the_detection_without_skipping_days(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let (admin, _) = admin_and_head(&clinic).await?;
    // A Friday evening, so a weekend falls inside the 72 hours...
    app.travel_to("2027-01-08T15:00:00Z".parse::<laravel::time::Timestamp>()?);
    let breach = clinic.post(&admin, "/api/data-breaches", report(true)).await?.ok()["breach"].clone();
    assert_eq!(breach["attack_due_at"], "2027-01-09T15:00:00Z");
    assert_eq!(breach["authority_due_at"], "2027-01-11T15:00:00Z");

    let url = format!("/api/data-breaches/{}", breach["id"].as_str().unwrap());
    let reminders = async || -> laravel::Result<usize> {
        remind().await?;
        remind().await?;
        Ok(clinic
            .told(&admin)
            .iter()
            .filter(|kind| **kind == "data_breach.deadline")
            .count())
    };
    assert_eq!(reminders().await?, 0);
    app.travel(13.hours());
    assert_eq!(reminders().await?, 1);
    app.travel(12.hours());
    assert_eq!(reminders().await?, 2);

    clinic
        .patch(
            &admin,
            &url,
            json!({ "attack_reported_at": laravel::now().timestamp() }),
        )
        .await?
        .ok();
    app.travel(12.hours());
    assert_eq!(reminders().await?, 3);
    clinic
        .patch(
            &admin,
            &url,
            json!({ "authority_notified_at": laravel::now().timestamp(), "patients_notified_at": laravel::now().timestamp() }),
        )
        .await?
        .ok();
    app.travel(5.days());
    assert_eq!(reminders().await?, 3);

    Ok(())
}

#[laravel::test]
async fn only_the_head_concludes_how_serious_it_is(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let (admin, head) = admin_and_head(&clinic).await?;
    let breach = clinic.post(&admin, "/api/data-breaches", report(false)).await?.ok();
    let url = format!("/api/data-breaches/{}", breach["breach"]["id"].as_str().unwrap());

    clinic
        .patch(&admin, &url, json!({ "breach_level": "Cao" }))
        .await?
        .refused(403);
    let concluded = clinic.patch(&head, &url, json!({ "breach_level": "Cao" })).await?.ok();

    assert_eq!(concluded["breach"]["breach_level"], "Cao");
    assert!(concluded["breach"]["concluded_at"].is_string());
    assert_eq!(concluded["breach"]["actions_taken"], "Đã khóa tài khoản");
    let listed = clinic.get(&admin, "/api/data-breaches").await?.ok();
    assert_eq!(listed["breaches"][0]["breach_level"], "Cao");

    Ok(())
}

#[laravel::test]
async fn nothing_is_stored_when_the_log_cannot_be_written(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let (admin, _) = admin_and_head(&clinic).await?;
    db::query!("ALTER TABLE access_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;

    let token = app::services::jwt::issue_tokens(&admin, None).await?.access_token;
    app.post("/api/data-breaches")
        .token(&token)
        .json(report(false))
        .await
        .assert_status(500);

    assert_eq!(DataBreach::query().count().await?, 0);

    Ok(())
}
