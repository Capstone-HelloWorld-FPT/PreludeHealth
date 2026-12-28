use app::models::{AccessLog, AccessResult, Account, Patient, PermissionNode, ProfileStatus, SubjectType};
use app::services::audit::{self, Entry};
use app::services::client_requests;
use app::services::jwt;
use app::services::permissions::NodePattern;
use app::services::refusal::Refusal;
use laravel::db;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::testing::prelude::*;

#[laravel::test]
async fn an_entry_says_who_did_what_to_whom_and_when(_app: Application) -> laravel::Result<()> {
    let receptionist = Account::factory().create().await?;
    let patient = patient(&receptionist, None).await?;
    let happened_at = laravel::now().minus(2.hours()).into();

    Entry::new(&receptionist, "receptionist", "patient.updated")
        .patient(patient.id)
        .entity("patient", patient.id)
        .changed(&["phone"])
        .occurred_at(happened_at)
        .record()
        .await?;

    let log = AccessLog::query().first_or_fail().await?;
    assert_eq!(log.account_id, Some(receptionist.id));
    assert_eq!(log.actor_role, "receptionist");
    assert_eq!(log.action, "patient.updated");
    assert_eq!(log.result, AccessResult::Allowed);
    assert_eq!(log.patient_id, Some(patient.id));
    assert_eq!(log.entity_id, Some(patient.id.to_string()));
    assert_eq!(log.metadata, json!({ "changed": ["phone"] }));
    assert!(log.occurred_at.is_some_and(|at| at < log.created_at));

    Ok(())
}

#[laravel::test]
async fn a_change_is_undone_when_its_entry_cannot_be_written(_app: Application) -> laravel::Result<()> {
    let receptionist = Account::factory().create().await?;
    let patient = patient(&receptionist, None).await?;

    let result = db::transaction(async |_| {
        let id = patient.id;
        db::query!("DELETE FROM patients WHERE id = {id}").delete().await?;
        refused_entry(&receptionist).record().await
    })
    .await;

    assert!(result.is_err());
    assert!(Patient::find(patient.id).await?.is_some());
    assert_eq!(AccessLog::query().count().await?, 0);
    assert_eq!(queued().await?, 0);

    Ok(())
}

#[laravel::test]
async fn an_emergency_goes_on_and_its_entry_is_written_later(_app: Application) -> laravel::Result<()> {
    let doctor = Account::factory().create().await?;
    let missing = Uuid::from_u128(7);
    let happened_at = laravel::now().minus(3.hours()).into();

    // The log refuses this entry because its patient doesn't exist yet...
    let patient_id = db::transaction(async |_| {
        let saved = patient(&doctor, None).await?;
        Entry::new(&doctor, "doctor", "alert.created")
            .patient(missing)
            .occurred_at(happened_at)
            .record_urgent()
            .await;

        Ok(saved.id)
    })
    .await?;
    assert!(Patient::find(patient_id).await?.is_some());
    assert_eq!((AccessLog::query().count().await?, queued().await?), (0, 1));

    audit::write_queued().await?;
    assert_eq!((AccessLog::query().count().await?, queued().await?), (0, 1));

    patient(&doctor, Some(missing)).await?;
    audit::write_queued().await?;
    assert_eq!((AccessLog::query().count().await?, queued().await?), (1, 0));

    let log = AccessLog::query().first_or_fail().await?;
    assert_eq!(log.action, "alert.created");
    assert_eq!(log.patient_id, Some(missing));
    assert!(log.occurred_at.is_some_and(|at| at < log.created_at));

    Ok(())
}

#[laravel::test]
async fn entries_cannot_be_changed_or_removed(_app: Application) -> laravel::Result<()> {
    let doctor = Account::factory().create().await?;
    Entry::new(&doctor, "doctor", "patient.viewed")
        .denied()
        .record()
        .await?;

    for statement in [
        "UPDATE access_logs SET action = 'nothing'",
        "DELETE FROM access_logs",
        "TRUNCATE access_logs",
    ] {
        let result = db::transaction(async |tx| {
            tx.query(statement).statement().await?;
            Ok(())
        })
        .await;
        assert!(result.is_err(), "{statement} was accepted");
    }
    assert_eq!(AccessLog::query().first_or_fail().await?.result, AccessResult::Denied);

    Ok(())
}

#[laravel::test]
async fn a_repeated_client_key_returns_the_first_outcome(_app: Application) -> laravel::Result<()> {
    let receptionist = Account::factory().create().await?;
    let someone_else = Account::factory().create().await?;
    let key = Uuid::from_u128(1);
    let create_patient = async |account: &Account, action: &str| {
        client_requests::once(account, key, action, async || Ok(patient(account, None).await?.id)).await
    };

    let first = create_patient(&receptionist, "patient.create").await?;
    assert_eq!(create_patient(&receptionist, "patient.create").await?, first);
    assert_eq!(Patient::query().count().await?, 1);

    let reused = create_patient(&receptionist, "visit.create").await;
    assert!(reused.is_err_and(|error| {
        error
            .downcast_ref::<Refusal>()
            .is_some_and(|it| it.code == "client_key_reused")
    }));

    assert_ne!(create_patient(&someone_else, "patient.create").await?, first);

    Ok(())
}

#[laravel::test]
async fn a_failed_request_can_be_sent_again(_app: Application) -> laravel::Result<()> {
    let receptionist = Account::factory().create().await?;
    let key = Uuid::from_u128(1);

    let failed: laravel::Result<Uuid> = client_requests::once(&receptionist, key, "patient.create", async || {
        patient(&receptionist, None).await?;
        Err(laravel::abort(422))
    })
    .await;
    assert!(failed.is_err());
    assert_eq!(Patient::query().count().await?, 0);

    client_requests::once(&receptionist, key, "patient.create", async || {
        Ok(patient(&receptionist, None).await?.id)
    })
    .await?;
    assert_eq!(Patient::query().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn a_permission_change_is_undone_when_its_log_fails(app: Application) -> laravel::Result<()> {
    db::query!("ALTER TABLE permission_audit_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;
    let admin = Account::factory().create().await?;
    create!(PermissionNode {
        subject_type: SubjectType::Account,
        subject_id: admin.id,
        node: NodePattern::everything(),
        allowed: true,
    })
    .await?;
    let token = jwt::issue_tokens(&admin, None).await?.access_token;

    app.post("/api/roles")
        .token(&token)
        .json(json!({ "name": "nurse", "display_name": "Nurse" }))
        .await
        .assert_status(500);

    app.assert_database_missing("roles", json!({ "name": "nurse" })).await;

    Ok(())
}

/// An entry the log can't accept, because its patient doesn't exist.
fn refused_entry(account: &Account) -> Entry {
    Entry::new(account, "receptionist", "patient.deleted").patient(Uuid::from_u128(404))
}

async fn queued() -> laravel::Result<i64> {
    Ok(db::query!("SELECT count(*) FROM queued_access_logs")
        .scalar::<i64>()
        .await?
        .unwrap_or_default())
}

async fn patient(created_by: &Account, id: Option<Uuid>) -> laravel::Result<Patient> {
    let account_id = Account::factory().create().await?.id;

    create!(Patient {
        id: id.unwrap_or_else(|| Uuid::from_u128(1_000 + u128::from(account_id.unsigned_abs()))),
        account_id,
        created_by: created_by.id,
        national_id_enc: "001099012345",
        national_id_hash: format!("{account_id:064}"),
        profile_status: ProfileStatus::Active,
    })
    .await
}
