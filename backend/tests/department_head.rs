use app::models::{
    AccessLog, Account, AccountRole, AccountStatus, Doctor, HeadDelegation, PermissionNode, PracticeRegistration, Role,
    StoredFile, SubjectType,
};
use app::port::files::{FakeFiles, Files};
use app::port::heads::{Head, Heads};
use app::port::notices::{FakeNotices, Notices};
use app::services::permissions::NodePattern;
use app::services::{heads, jwt};
use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{Uuid, uuid7};
use laravel::testing::prelude::*;
use laravel::time::civil::Date;
use serde_json::Value;
use std::sync::Arc;

async fn token(account_id: i64) -> laravel::Result<String> {
    let account = Account::find_or_fail(account_id).await?;

    Ok(jwt::issue_tokens(&account, None).await?.access_token)
}

async fn holder_of(role: &str) -> laravel::Result<i64> {
    let account = Account::factory().create().await?;
    let role = Role::query().filter(Role::name.eq(role)).first_or_fail().await?;
    create!(AccountRole {
        account_id: account.id,
        role_id: role.id,
    })
    .await?;

    Ok(account.id)
}

/// A full-time doctor who may be the head.
async fn doctor() -> laravel::Result<i64> {
    let account_id = holder_of("doctor").await?;
    create!(Doctor { account_id }).await?;
    create!(PracticeRegistration {
        account_id,
        version_no: 1,
        license_no: "CCHN-0001",
        practice_scope: "Phục hồi chức năng",
        practising_since: Date::constant(2015, 6, 1),
        status: "completed",
    })
    .await?;

    Ok(account_id)
}

async fn head() -> laravel::Result<i64> {
    let id = doctor().await?;
    let mut doctor = Doctor::find_or_fail(id).await?;
    update!(doctor {
        is_department_head: true
    })
    .await?;

    Ok(id)
}

fn day(offset: i64) -> laravel::Result<Date> {
    Ok(heads::today()?.saturating_add(offset.days()))
}

async fn with_file(app: &Application) -> laravel::Result<Uuid> {
    let file = create!(StoredFile {
        kind: "delegation_document",
        object_key: "test/document",
        mime_type: "application/pdf",
        size_bytes: 1,
        sha256: "0".repeat(64),
        key_ref: "test",
    })
    .await?;
    let files = FakeFiles::default();
    files.usable.set(vec![file.id]);
    app.swap_as(Arc::new(files) as Arc<dyn Files>);

    Ok(file.id)
}

/// Asks to have `delegate` stand in for the head between two days counted from today.
fn standing_in(delegate: i64, first: i64, last: i64, document: Uuid) -> laravel::Result<Value> {
    Ok(json!({
        "delegate_id": delegate,
        "kind": "head",
        "starts_on": day(first)?,
        "ends_on": day(last)?,
        "document_file_id": document,
    }))
}

async fn current(app: &Application) -> laravel::Result<Option<Head>> {
    app.resolve::<dyn Heads>().await.current().await
}

fn acting(account_id: i64, head: i64) -> Head {
    Head {
        account_id,
        acting_for_id: Some(head),
    }
}

fn in_person(account_id: i64) -> Head {
    Head {
        account_id,
        acting_for_id: None,
    }
}

#[laravel::test]
async fn an_administrator_chooses_the_only_head(app: Application) -> laravel::Result<()> {
    let admin = token(holder_of("admin").await?).await?;
    let (first, second) = (doctor().await?, doctor().await?);
    assert_eq!(current(&app).await?, None);

    for doctor_id in [first, second, second] {
        app.put("/api/department-head")
            .token(&admin)
            .json(json!({ "doctor_id": doctor_id }))
            .await
            .assert_ok()
            .assert_json_path("head.id", doctor_id);
    }

    assert_eq!(current(&app).await?, Some(in_person(second)));
    assert_eq!(
        Doctor::query()
            .filter(Doctor::is_department_head.eq(true))
            .count()
            .await?,
        1
    );
    // Choosing the same doctor again changed nothing...
    assert_eq!(AccessLog::query().count().await?, 2);

    Ok(())
}

#[laravel::test]
async fn only_an_administrator_chooses_the_head(app: Application) -> laravel::Result<()> {
    let head = head().await?;
    let other = doctor().await?;
    let body = json!({ "doctor_id": other });

    app.put("/api/department-head").json(&body).await.assert_unauthorized();
    for account in [head, other, holder_of("receptionist").await?] {
        app.put("/api/department-head")
            .token(&token(account).await?)
            .json(&body)
            .await
            .assert_forbidden();
    }
    assert_eq!(current(&app).await?, Some(in_person(head)));

    Ok(())
}

#[laravel::test]
async fn a_doctor_who_does_not_qualify_cannot_be_the_head(app: Application) -> laravel::Result<()> {
    let admin = token(holder_of("admin").await?).await?;

    let part_time = doctor().await?;
    let mut row = Doctor::find_or_fail(part_time).await?;
    update!(row {
        employment_type: "part_time"
    })
    .await?;

    let suspended = doctor().await?;
    let mut row = Account::find_or_fail(suspended).await?;
    update!(row {
        status: AccountStatus::Suspended
    })
    .await?;

    let mut refused = vec![part_time, suspended, holder_of("receptionist").await?, 0];
    for change in [
        "practising_since = current_date - interval '35 months'",
        "practising_since = NULL",
        "practice_scope = 'Nội khoa'",
        "license_expires_on = current_date - 2",
        "status = 'submitted'",
        "ended_at = now()",
    ] {
        let id = doctor().await?;
        db::transaction(async |tx| {
            tx.query(db::sqlx::AssertSqlSafe(format!(
                "UPDATE practice_registrations SET {change} WHERE account_id = {id}"
            )))
            .statement()
            .await?;
            Ok(())
        })
        .await?;
        refused.push(id);
    }

    for doctor_id in refused {
        app.put("/api/department-head")
            .token(&admin)
            .json(json!({ "doctor_id": doctor_id }))
            .await
            .assert_invalid(&["doctor_id"]);
    }
    assert_eq!(current(&app).await?, None);

    Ok(())
}

#[laravel::test]
async fn a_delegate_acts_for_the_head_only_while_it_runs(app: Application) -> laravel::Result<()> {
    let (head, delegate) = (head().await?, doctor().await?);
    let document = with_file(&app).await?;

    app.post("/api/head-delegations")
        .token(&token(head).await?)
        .json(standing_in(delegate, 1, 3, document)?)
        .await
        .assert_created()
        .assert_json_path("delegation.delegate.id", delegate)
        .assert_json_path("delegation.kind", "head");
    assert_eq!(current(&app).await?, Some(in_person(head)));

    app.travel(1.day());
    assert_eq!(current(&app).await?, Some(acting(delegate, head)));
    app.travel(2.days());
    assert_eq!(current(&app).await?, Some(acting(delegate, head)));
    app.travel(1.day());
    assert_eq!(current(&app).await?, Some(in_person(head)));

    Ok(())
}

#[laravel::test]
async fn a_revoked_delegation_stops_at_once(app: Application) -> laravel::Result<()> {
    let (head, delegate) = (head().await?, doctor().await?);
    let (head_token, delegate_token) = (token(head).await?, token(delegate).await?);
    let document = with_file(&app).await?;
    let created = app
        .post("/api/head-delegations")
        .token(&head_token)
        .json(standing_in(delegate, 0, 10, document)?)
        .await
        .assert_created()
        .json();
    let url = format!(
        "/api/head-delegations/{}",
        created["delegation"]["id"].as_str().unwrap()
    );
    assert_eq!(current(&app).await?, Some(acting(delegate, head)));

    // A delegate can't extend or end what they were given...
    app.delete(&url).token(&delegate_token).await.assert_forbidden();
    app.post("/api/head-delegations")
        .token(&delegate_token)
        .json(standing_in(delegate, 11, 20, document)?)
        .await
        .assert_forbidden();

    for _ in 0..2 {
        app.delete(&url).token(&head_token).await.assert_no_content();
    }
    assert_eq!(current(&app).await?, Some(in_person(head)));
    app.delete(format!("/api/head-delegations/{}", uuid7()))
        .token(&head_token)
        .await
        .assert_not_found();
    let listed = app.get("/api/head-delegations").token(&head_token).await.json();
    assert!(listed["delegations"][0]["revoked_at"].is_string());

    let actions: Vec<String> = AccessLog::query()
        .order_by(AccessLog::created_at.asc())
        .get()
        .await?
        .into_iter()
        .map(|log| log.action)
        .collect();
    assert_eq!(actions, ["head_delegation.created", "head_delegation.revoked"]);

    Ok(())
}

#[laravel::test]
async fn a_delegate_chooses_the_second_approver_in_the_heads_name(app: Application) -> laravel::Result<()> {
    let (head, delegate, approver) = (head().await?, doctor().await?, doctor().await?);
    let delegate_token = token(delegate).await?;
    let document = with_file(&app).await?;
    let body = json!({ "delegate_id": approver, "kind": "second_approver", "starts_on": day(0)? });
    let choose = async || {
        app.post("/api/head-delegations")
            .token(&delegate_token)
            .json(&body)
            .await
    };

    choose().await.assert_forbidden();
    app.post("/api/head-delegations")
        .token(&token(head).await?)
        .json(standing_in(delegate, 0, 10, document)?)
        .await
        .assert_created();
    choose().await.assert_created();

    let log = AccessLog::query()
        .filter(AccessLog::account_id.eq(delegate))
        .first_or_fail()
        .await?;
    assert_eq!(
        (log.action.as_str(), log.acting_for_id),
        ("head_delegation.created", Some(head))
    );

    Ok(())
}

#[laravel::test]
async fn a_delegation_that_runs_out_is_logged_once(app: Application) -> laravel::Result<()> {
    let head = token(head().await?).await?;
    let document = with_file(&app).await?;
    app.post("/api/head-delegations")
        .token(&head)
        .json(standing_in(doctor().await?, 0, 3, document)?)
        .await
        .assert_created();
    let expired = async || {
        heads::log_expired().await?;
        AccessLog::query()
            .filter(AccessLog::action.eq("head_delegation.expired"))
            .count()
            .await
    };

    app.travel(3.days());
    assert_eq!(expired().await?, 0);
    // The scheduler was down for a few days...
    app.travel(5.days());
    assert_eq!(expired().await?, 1);
    assert_eq!(expired().await?, 1);

    Ok(())
}

#[laravel::test]
async fn a_new_head_ends_the_former_heads_delegations(app: Application) -> laravel::Result<()> {
    let (former, delegate, next) = (head().await?, doctor().await?, doctor().await?);
    let document = with_file(&app).await?;
    app.post("/api/head-delegations")
        .token(&token(former).await?)
        .json(standing_in(delegate, 0, 10, document)?)
        .await
        .assert_created();

    app.put("/api/department-head")
        .token(&token(holder_of("admin").await?).await?)
        .json(json!({ "doctor_id": next }))
        .await
        .assert_ok();

    assert_eq!(current(&app).await?, Some(in_person(next)));
    assert_eq!(
        AccessLog::query()
            .filter(AccessLog::action.eq("head_delegation.revoked"))
            .count()
            .await?,
        1
    );
    app.get("/api/head-delegations")
        .token(&token(former).await?)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn one_delegate_at_a_time(app: Application) -> laravel::Result<()> {
    let head = token(head().await?).await?;
    let (first, second) = (doctor().await?, doctor().await?);
    let document = with_file(&app).await?;
    let ask = async |delegate, from, to| {
        let body = standing_in(delegate, from, to, document)?;
        Ok::<_, laravel::Error>(app.post("/api/head-delegations").token(&head).json(body).await)
    };

    ask(first, 5, 10).await?.assert_created();
    for (from, to) in [(10, 12), (0, 5), (6, 7), (0, 20)] {
        ask(second, from, to)
            .await?
            .assert_status(409)
            .assert_json_path("code", "wrong_state");
    }
    ask(second, 11, 12).await?.assert_created();

    Ok(())
}

#[laravel::test]
async fn ninety_days_away_needs_a_written_approval(app: Application) -> laravel::Result<()> {
    let head = token(head().await?).await?;
    let delegate = doctor().await?;
    let document = with_file(&app).await?;
    let ask = async |body: Value| app.post("/api/head-delegations").token(&head).json(body).await;

    ask(standing_in(delegate, 0, 89, document)?)
        .await
        .assert_status(409)
        .assert_json_path("code", "approval_document_missing");
    ask(standing_in(delegate, 0, 59, document)?).await.assert_created();

    // Two shorter delegations in a row are the same absence...
    let mut next = standing_in(delegate, 60, 100, document)?;
    ask(next.clone())
        .await
        .assert_status(409)
        .assert_json_path("code", "approval_document_missing");
    next["approval_file_id"] = json!(document);
    ask(next).await.assert_created();

    Ok(())
}

#[laravel::test]
async fn a_delegation_with_wrong_details_is_refused(app: Application) -> laravel::Result<()> {
    let head_id = head().await?;
    let head = token(head_id).await?;
    let delegate = doctor().await?;
    let document = with_file(&app).await?;
    let good = standing_in(delegate, 0, 10, document)?;
    let newcomer = doctor().await?;
    db::query!("UPDATE practice_registrations SET practising_since = current_date - interval '35 months' WHERE account_id = {newcomer}")
        .update()
        .await?;

    for (field, value) in [
        ("delegate_id", json!(head_id)),
        ("delegate_id", json!(newcomer)),
        ("delegate_id", json!(holder_of("receptionist").await?)),
        ("kind", json!("anything")),
        ("ends_on", json!(null)),
        ("ends_on", json!(day(-1)?)),
        ("document_file_id", json!(null)),
        ("document_file_id", json!(uuid7())),
        ("approval_file_id", json!(uuid7())),
    ] {
        let mut body = good.clone();
        body[field] = value;
        app.post("/api/head-delegations")
            .token(&head)
            .json(body)
            .await
            .assert_invalid(&[field]);
    }
    assert_eq!(HeadDelegation::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn a_delegation_needs_a_head(app: Application) -> laravel::Result<()> {
    let document = with_file(&app).await?;

    app.post("/api/head-delegations")
        .token(&token(holder_of("admin").await?).await?)
        .json(standing_in(doctor().await?, 0, 10, document)?)
        .await
        .assert_status(409)
        .assert_json_path("code", "wrong_state");

    Ok(())
}

#[laravel::test]
async fn the_second_approver_never_approves_their_own_requests(app: Application) -> laravel::Result<()> {
    let head = token(head().await?).await?;
    let approver = doctor().await?;
    let document = with_file(&app).await?;
    let heads = app.resolve::<dyn Heads>().await;
    assert_eq!(heads.second_approver().await?, None);

    app.post("/api/head-delegations")
        .token(&head)
        .json(json!({ "delegate_id": approver, "kind": "second_approver", "starts_on": day(0)? }))
        .await
        .assert_created();
    assert_eq!(heads.second_approver().await?, Some(approver));

    app.post("/api/head-delegations")
        .token(&head)
        .json(standing_in(approver, 0, 10, document)?)
        .await
        .assert_created();
    assert_eq!(heads.second_approver().await?, None);

    Ok(())
}

#[laravel::test]
async fn a_suspended_delegate_stops_acting(app: Application) -> laravel::Result<()> {
    let (head, delegate) = (head().await?, doctor().await?);
    let document = with_file(&app).await?;
    app.post("/api/head-delegations")
        .token(&token(head).await?)
        .json(standing_in(delegate, 0, 10, document)?)
        .await
        .assert_created();

    let mut account = Account::find_or_fail(delegate).await?;
    update!(account {
        status: AccountStatus::Suspended
    })
    .await?;

    assert_eq!(current(&app).await?, Some(in_person(head)));

    Ok(())
}

#[laravel::test]
async fn changes_are_undone_when_their_log_fails(app: Application) -> laravel::Result<()> {
    let head = head().await?;
    let delegate = doctor().await?;
    let document = with_file(&app).await?;
    db::query!("ALTER TABLE access_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;

    app.put("/api/department-head")
        .token(&token(holder_of("admin").await?).await?)
        .json(json!({ "doctor_id": delegate }))
        .await
        .assert_status(500);
    app.post("/api/head-delegations")
        .token(&token(head).await?)
        .json(standing_in(delegate, 0, 10, document)?)
        .await
        .assert_status(500);

    assert_eq!(current(&app).await?, Some(in_person(head)));
    assert_eq!(HeadDelegation::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn a_long_absence_is_reminded_on_the_15th_90th_and_180th_day(app: Application) -> laravel::Result<()> {
    let (head, delegate, admin) = (head().await?, doctor().await?, holder_of("admin").await?);
    let document = with_file(&app).await?;
    let notices = Arc::new(FakeNotices::default());
    app.swap_as(Arc::clone(&notices) as Arc<dyn Notices>);
    let mut body = standing_in(delegate, 0, 200, document)?;
    body["approval_file_id"] = json!(document);
    app.post("/api/head-delegations")
        .token(&token(head).await?)
        .json(body)
        .await
        .assert_created();

    let mut reminded = Vec::new();
    for day in 1..=185 {
        let before = notices.notified.get().len();
        heads::remind_about_absence().await?;
        if notices.notified.get().len() > before {
            reminded.push(day);
        }
        app.travel(1.day());
    }

    assert_eq!(reminded, [15, 90, 180]);
    let mut told: Vec<i64> = notices.notified.get()[..3].iter().map(|(id, _)| *id).collect();
    told.sort_unstable();
    let mut expected = [head, delegate, admin];
    expected.sort_unstable();
    assert_eq!(told, expected);

    Ok(())
}

#[laravel::test]
async fn the_clinics_roles_exist_and_cannot_be_deleted(app: Application) -> laravel::Result<()> {
    let admin = token(holder_of("admin").await?).await?;

    for name in Role::BUILT_IN {
        let role = Role::query().filter(Role::name.eq(name)).first_or_fail().await?;
        app.delete(format!("/api/roles/{}", role.id))
            .token(&admin)
            .await
            .assert_forbidden();
    }

    Ok(())
}

async fn access(app: &Application, token: &str) -> Value {
    app.get("/api/me/roles").token(token).await.assert_ok().json()["access"].clone()
}

#[laravel::test]
async fn everyone_sees_their_own_roles(app: Application) -> laravel::Result<()> {
    app.get("/api/me/roles").await.assert_unauthorized();

    let (head, delegate) = (head().await?, doctor().await?);
    let document = with_file(&app).await?;
    app.post("/api/head-delegations")
        .token(&token(head).await?)
        .json(standing_in(delegate, 0, 10, document)?)
        .await
        .assert_created();
    let doctors = json!(["patients.view", "patients.records.view"]);
    assert_eq!(
        access(&app, &token(head).await?).await,
        json!({
            "roles": ["doctor"], "is_department_head": true, "is_acting_head": false,
            "permissions": doctors, "area": "work", "areas": ["work"],
        })
    );
    assert_eq!(
        access(&app, &token(delegate).await?).await,
        json!({
            "roles": ["doctor"], "is_department_head": false, "is_acting_head": true,
            "permissions": doctors, "area": "work", "areas": ["work"],
        })
    );

    let nobody = Account::factory().create().await?.id;
    for (account, roles) in [(holder_of("patient").await?, json!(["patient"])), (nobody, json!([]))] {
        assert_eq!(
            access(&app, &token(account).await?).await,
            json!({
                "roles": roles, "is_department_head": false, "is_acting_head": false,
                "permissions": [], "area": "personal", "areas": ["personal"],
            })
        );
    }

    let admin = access(&app, &token(holder_of("admin").await?).await?).await;
    assert_eq!(admin["roles"], json!(["admin"]));
    assert!(
        !admin["permissions"]
            .as_array()
            .unwrap()
            .contains(&json!("patients.records.view"))
    );

    Ok(())
}

#[laravel::test]
async fn staff_permissions_count_only_at_work(app: Application) -> laravel::Result<()> {
    let head = head().await?;
    let patient = Role::query().filter(Role::name.eq("patient")).first_or_fail().await?;
    create!(AccountRole {
        account_id: head,
        role_id: patient.id,
    })
    .await?;
    create!(PermissionNode {
        subject_type: SubjectType::Account,
        subject_id: head,
        node: NodePattern::new("roles.view"),
        allowed: true,
    })
    .await?;
    let mut account = Account::find_or_fail(head).await?;
    update!(account {
        email: "head@example.test",
        password: "mat-khau-thu-1"
    })
    .await?;

    let work = app
        .post("/api/auth/session")
        .json(json!({ "email": "head@example.test", "password": "mat-khau-thu-1" }))
        .await;
    work.assert_created();
    app.get("/api/roles").with_cookies_from(&work).await.assert_ok();
    app.get("/api/head-delegations")
        .with_cookies_from(&work)
        .await
        .assert_ok();

    // BE-09 adds the API that switches; a refreshed session keeps the area it is in...
    db::query!("UPDATE refresh_tokens SET area = 'personal'")
        .update()
        .await?;
    let personal = app.post("/api/auth/session/tokens").with_cookies_from(&work).await;
    personal.assert_created();

    app.get("/api/roles")
        .with_cookies_from(&personal)
        .await
        .assert_forbidden();
    app.get("/api/head-delegations")
        .with_cookies_from(&personal)
        .await
        .assert_forbidden();
    assert_eq!(
        app.get("/api/me/roles").with_cookies_from(&personal).await.json()["access"],
        json!({
            "roles": ["patient"], "is_department_head": false, "is_acting_head": false,
            "permissions": [], "area": "personal", "areas": ["work", "personal"],
        })
    );

    Ok(())
}
