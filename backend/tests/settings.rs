use app::models::{AccessLog, Account, AccountRole, ClinicSetting, DelegationKind, Doctor, HeadDelegation, Role};
use app::port::settings::{Choices, Settings, TherapistAssigner};
use app::services::refusal::Refusal;
use app::services::{heads, jwt, settings};
use laravel::db;
use laravel::model::create;
use laravel::prelude::*;
use laravel::testing::TestResponse;
use laravel::testing::prelude::*;
use serde_json::Value;

async fn token(account_id: i64) -> laravel::Result<String> {
    let account = Account::find_or_fail(account_id).await?;

    Ok(jwt::issue_tokens(&account, None).await?.access_token)
}

async fn holder_of(role: &str) -> laravel::Result<i64> {
    let account_id = Account::factory().create().await?.id;
    let role_id = Role::query().filter(Role::name.eq(role)).first_or_fail().await?.id;
    create!(AccountRole { account_id, role_id }).await?;

    Ok(account_id)
}

async fn doctor(is_department_head: bool) -> laravel::Result<i64> {
    let account_id = holder_of("doctor").await?;
    create!(Doctor {
        account_id,
        is_department_head,
    })
    .await?;

    Ok(account_id)
}

async fn save(app: &Application, token: &str, key: &str, body: Value) -> TestResponse {
    app.put(format!("/api/settings/{key}")).token(token).json(body).await
}

async fn number(app: &Application, key: &str) -> laravel::Result<i64> {
    app.resolve::<dyn Settings>().await.number(key).await
}

#[laravel::test]
async fn each_number_is_changed_only_by_its_owner(app: Application) -> laravel::Result<()> {
    let head = token(doctor(true).await?).await?;
    let admin = token(holder_of("admin").await?).await?;
    let clinical = json!({ "value": 4, "reason": "Trưởng khoa chốt" });

    app.get("/api/settings").await.assert_unauthorized();
    app.put("/api/settings/missed_sessions_limit")
        .json(&clinical)
        .await
        .assert_unauthorized();

    save(&app, &head, "missed_sessions_limit", clinical.clone())
        .await
        .assert_ok();
    save(&app, &admin, "login_failures_max", clinical.clone())
        .await
        .assert_ok();
    save(&app, &admin, "missed_sessions_limit", clinical.clone())
        .await
        .assert_forbidden();
    save(&app, &head, "login_failures_max", clinical.clone())
        .await
        .assert_forbidden();

    for person in [
        doctor(false).await?,
        holder_of("receptionist").await?,
        holder_of("therapist").await?,
        holder_of("patient").await?,
    ] {
        let person = token(person).await?;
        app.get("/api/settings").token(&person).await.assert_forbidden();
        for key in ["missed_sessions_limit", "login_failures_max", "no_such_number"] {
            save(&app, &person, key, clinical.clone()).await.assert_forbidden();
        }
    }
    assert_eq!(ClinicSetting::query().count().await?, 2);

    Ok(())
}

#[laravel::test]
async fn a_setting_outside_the_list_is_refused(app: Application) -> laravel::Result<()> {
    let head = token(doctor(true).await?).await?;

    save(&app, &head, "no_such_number", json!({ "value": 1 }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn a_value_that_makes_no_sense_is_refused(app: Application) -> laravel::Result<()> {
    let head = token(doctor(true).await?).await?;

    for (key, value) in [
        ("missed_sessions_limit", json!(0)),
        ("missed_sessions_limit", json!(-3)),
        ("missed_sessions_limit", json!(2.5)),
        ("missed_sessions_limit", json!("3")),
        ("missed_sessions_limit", json!(null)),
        ("missed_sessions_limit", json!(10_001)),
        ("barthel_worsening_points", json!(0)),
        ("barthel_worsening_points", json!(12)),
        ("barthel_worsening_points", json!(105)),
        ("adherence_percent_min", json!(101)),
        ("caution_exercises_at_home", json!(1)),
        ("therapist_assigned_by", json!("anybody")),
    ] {
        save(&app, &head, key, json!({ "value": value, "reason": "Thử" }))
            .await
            .assert_invalid(&["value"]);
    }
    for points in [5, 100] {
        let body = json!({ "value": points, "reason": "Thử" });
        save(&app, &head, "barthel_worsening_points", body).await.assert_ok();
    }

    Ok(())
}

#[laravel::test]
async fn a_number_nobody_saved_locks_what_needs_it(app: Application) -> laravel::Result<()> {
    for key in ["missed_sessions_limit", "waitlist_days"] {
        let error = number(&app, key).await.unwrap_err();
        let refusal = error.downcast_ref::<Refusal>().unwrap();
        assert_eq!(
            (refusal.code, refusal.setting.as_deref()),
            ("setting_missing", Some(key))
        );
    }
    // Technical numbers work from the first day...
    assert_eq!(number(&app, "login_failures_max").await?, 5);

    let head = token(doctor(true).await?).await?;
    save(&app, &head, "missed_sessions_limit", json!({ "value": 3 }))
        .await
        .assert_ok();
    assert_eq!(number(&app, "missed_sessions_limit").await?, 3);

    Ok(())
}

#[laravel::test]
async fn each_change_is_a_new_version_with_a_reason(app: Application) -> laravel::Result<()> {
    let head_id = doctor(true).await?;
    let head = token(head_id).await?;
    let key = "missed_sessions_limit";
    let change = json!({ "value": 5, "reason": "Vắng nhiều quá" });

    save(&app, &head, key, json!({ "value": 3 })).await.assert_ok();
    save(&app, &head, key, json!({ "value": 5 }))
        .await
        .assert_invalid(&["reason"]);
    // The second time is the same request sent again...
    for _ in 0..2 {
        save(&app, &head, key, change.clone())
            .await
            .assert_ok()
            .assert_json_path("setting.value", 5)
            .assert_json_path("setting.version_no", 2)
            .assert_json_path("setting.reason", "Vắng nhiều quá")
            .assert_json_path("setting.changed_by.id", head_id);
    }

    assert_eq!(number(&app, key).await?, 5);
    let versions = ClinicSetting::query()
        .order_by(ClinicSetting::version_no.asc())
        .get()
        .await?;
    let values: Vec<_> = versions.iter().map(|version| version.value.clone()).collect();
    assert_eq!(values, [json!(3), json!(5)]);
    assert_eq!(AccessLog::query().count().await?, 2);

    Ok(())
}

#[laravel::test]
async fn a_change_is_undone_when_its_log_fails(app: Application) -> laravel::Result<()> {
    let head = token(doctor(true).await?).await?;
    db::query!("ALTER TABLE access_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;

    save(&app, &head, "missed_sessions_limit", json!({ "value": 3 }))
        .await
        .assert_status(500);
    assert_eq!(ClinicSetting::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn a_delegate_changes_numbers_in_the_heads_name(app: Application) -> laravel::Result<()> {
    let (head, delegate) = (doctor(true).await?, doctor(false).await?);
    create!(HeadDelegation {
        head_doctor_id: head,
        delegate_doctor_id: delegate,
        kind: DelegationKind::Head,
        starts_on: heads::today()?,
        ends_on: heads::today()?,
        created_by: head,
    })
    .await?;

    save(
        &app,
        &token(delegate).await?,
        "missed_sessions_limit",
        json!({ "value": 3 }),
    )
    .await
    .assert_ok();

    let log = AccessLog::query().first_or_fail().await?;
    assert_eq!((log.account_id, log.acting_for_id), (Some(delegate), Some(head)));
    assert_eq!(log.entity_id.as_deref(), Some("missed_sessions_limit"));

    Ok(())
}

#[laravel::test]
async fn the_heads_choices_have_defaults_until_changed(app: Application) -> laravel::Result<()> {
    let head = token(doctor(true).await?).await?;
    let settings = app.resolve::<dyn Settings>().await;
    assert_eq!(settings.choices().await?, Choices::default());

    // The default is already in force, so replacing it is a change...
    save(&app, &head, "therapist_assigned_by", json!({ "value": "main_doctor" }))
        .await
        .assert_invalid(&["reason"]);
    for (key, value) in [
        ("therapist_assigned_by", json!("main_doctor")),
        ("caution_exercises_at_home", json!(true)),
        ("discharge_paper_required", json!(true)),
    ] {
        save(&app, &head, key, json!({ "value": value, "reason": "Nhóm chốt" }))
            .await
            .assert_ok();
    }

    let choices = settings.choices().await?;
    assert_eq!(choices.therapist_assigned_by, TherapistAssigner::MainDoctor);
    assert!(choices.caution_exercises_at_home && choices.discharge_paper_required);

    Ok(())
}

#[laravel::test]
async fn the_list_shows_what_is_saved_and_what_is_suggested(app: Application) -> laravel::Result<()> {
    let admin = token(holder_of("admin").await?).await?;
    save(
        &app,
        &admin,
        "login_lock_minutes",
        json!({ "value": 20, "reason": "Thử" }),
    )
    .await
    .assert_ok();

    let listed = app.get("/api/settings").token(&admin).await.assert_ok().json();
    let listed = listed["settings"].as_array().unwrap();
    let shown = |key: &str| {
        let setting = listed.iter().find(|setting| setting["key"] == key).unwrap();
        ["owner", "value", "suggested", "effect"].map(|field| setting[field].clone())
    };

    assert_eq!(listed.len(), settings::ALL.len());
    assert_eq!(
        shown("login_lock_minutes"),
        [json!("admin"), json!(20), json!(15), json!("default")]
    );
    assert_eq!(
        shown("missed_sessions_limit"),
        [json!("department_head"), json!(null), json!(3), json!("suggested")]
    );
    assert_eq!(
        shown("waitlist_days"),
        [json!("department_head"), json!(null), json!(null), json!("must_set")]
    );

    Ok(())
}

#[laravel::test]
async fn sign_in_locks_after_the_number_the_administrator_chose(app: Application) -> laravel::Result<()> {
    let admin = token(holder_of("admin").await?).await?;
    for (key, value) in [("login_failures_max", 2), ("login_lock_minutes", 30)] {
        save(&app, &admin, key, json!({ "value": value, "reason": "Siết lại" }))
            .await
            .assert_ok();
    }
    let person = Account::factory().create().await?;
    for _ in 0..2 {
        assert!(!Account::find_or_fail(person.id).await?.is_locked());
        person.record_failed_login().await?;
    }

    app.travel(29.minutes());
    assert!(Account::find_or_fail(person.id).await?.is_locked());
    app.travel(2.minutes());
    assert!(!Account::find_or_fail(person.id).await?.is_locked());

    Ok(())
}
