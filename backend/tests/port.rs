//! The ports in `port/`: fakes stand in for unfinished flows, only where no real person uses the application.

use std::path::Path;
use std::sync::Arc;
use std::{env, fs};

use app::port::NotConnected;
use app::port::care::{Care, FakeCare, Relation};
use app::port::files::Files;
use app::port::roadmaps::{ApprovedRoadmap, FakeRoadmaps, Roadmaps};
use app::port::settings::{FakeSettings, Settings, TherapistAssigner};
use app::port::shifts::{FakeShifts, HeldSlot, Shifts};
use app::services::refusal::Refusal;
use app::testing;
use laravel::prelude::*;
use laravel::str::uuid7;
use laravel::testing::prelude::*;

/// Fakes are allowed only while the ticket that owns the port, named on the file's first line, is open.
#[test]
fn a_closed_ticket_has_replaced_its_fake() {
    let backend = Path::new(env!("CARGO_MANIFEST_DIR"));
    let tasks = fs::read_to_string(backend.join(".spec/tasks.md")).unwrap();
    let mut ports = 0;

    for entry in fs::read_dir(backend.join("port")).unwrap() {
        let path = entry.unwrap().path();
        if path.extension().is_none_or(|extension| extension != "rs") || path.ends_with("mod.rs") {
            continue;
        }
        let source = fs::read_to_string(&path).unwrap();
        let ticket = source
            .strip_prefix("//! ")
            .and_then(|line| line.split_once(':'))
            .map(|(ticket, _)| format!("] `{ticket}`:"));
        let line = ticket.and_then(|ticket| tasks.lines().find(|line| line.contains(&ticket)));

        let line = line.unwrap_or_else(|| panic!("{}: no ticket of tasks.md on its first line", path.display()));
        assert!(
            !line.starts_with("- [x]") || !source.contains("super::fake("),
            "{}: the ticket is closed, but the fake is still registered",
            path.display()
        );
        ports += 1;
    }

    assert!(ports > 0);
}

/// Swapping in your own fake keeps working after the real implementation is connected.
#[laravel::test]
async fn a_test_decides_what_another_flow_answers(app: Application) -> laravel::Result<()> {
    let (doctor, patient) = (7, uuid7());
    let fake = Arc::new(FakeCare::default());
    app.swap_as(Arc::clone(&fake) as Arc<dyn Care>);
    let care = app.resolve::<dyn Care>().await;
    assert_eq!(care.relations(doctor, patient).await?, []);

    fake.relations.set(vec![(doctor, patient, Relation::MainDoctor)]);

    assert_eq!(care.relations(doctor, patient).await?, [Relation::MainDoctor]);
    assert_eq!(care.relations(doctor, uuid7()).await?, []);

    Ok(())
}

#[laravel::test]
async fn a_slot_is_found_only_by_its_own_shift_and_time(_app: Application) -> laravel::Result<()> {
    let starts_at = laravel::now().plus(1.day()).into();
    let slot = HeldSlot {
        shift_id: uuid7(),
        account_id: 7,
        starts_at,
        ends_at: laravel::now().plus(1.day()).plus(30.minutes()).into(),
    };
    let shifts = FakeShifts::default();
    shifts.free_slots.set(vec![slot.clone()]);

    assert_eq!(shifts.hold_slot(slot.shift_id, starts_at).await?, slot);
    assert!(shifts.is_working(7, starts_at).await?);
    assert!(!shifts.is_working(7, slot.ends_at).await?);
    let taken = shifts.hold_slot(uuid7(), starts_at).await;
    assert!(taken.is_err_and(|error| error.downcast_ref::<Refusal>().is_some_and(|it| it.code == "slot_full")));

    Ok(())
}

#[laravel::test]
async fn the_caller_sees_what_it_asked_another_flow_to_do(_app: Application) -> laravel::Result<()> {
    let episode = uuid7();
    let approved = ApprovedRoadmap {
        version_id: uuid7(),
        episode_id: episode,
        is_paused: false,
        exercises: vec![],
    };
    let roadmaps = FakeRoadmaps::default();
    roadmaps.approved.set(vec![approved]);

    roadmaps.pause(episode, "new stroke suspected").await?;

    assert_eq!(roadmaps.paused.get(), [episode]);
    assert!(
        roadmaps
            .approved(episode)
            .await?
            .is_some_and(|roadmap| roadmap.is_paused)
    );

    Ok(())
}

async fn limit(settings: Inject<dyn Settings>) -> laravel::Result<Json<i64>> {
    Ok(Json(settings.number("follow_up_tolerance_days").await?))
}

async fn usable(files: Inject<dyn Files>) -> laravel::Result<Json<bool>> {
    Ok(Json(files.is_usable(uuid7(), "photo", 1).await?))
}

#[laravel::test]
async fn nothing_risky_is_switched_on_by_default(_app: Application) -> laravel::Result<()> {
    let choices = FakeSettings::default().choices().await?;

    assert_eq!(choices.therapist_assigned_by, TherapistAssigner::Receptionist);
    assert!(!choices.caution_exercises_at_home);
    assert!(!choices.discharge_paper_required);

    Ok(())
}

fn app_with_a_consumer() -> Application {
    testing::configure()
        .with_routing(|routing, _| {
            routing.api(|route: &mut Router| {
                route.get("/limit", limit);
            });
        })
        .create()
}

/// Set up without the test database, which only `testing` may use.
fn app_with_a_consumer_on_staging() -> Application {
    app::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_routing(|routing, _| {
            routing.api(|route: &mut Router| {
                route.get("/usable", usable);
            });
        })
        .with_envs([
            ("APP_ENV", "staging"),
            ("JWT_SECRET", "test-jwt-secret-key-for-prelude-health-tests"),
            ("CACHE_STORE", "memory"),
            ("QUEUE_CONNECTION", "sync"),
            ("SESSION_DRIVER", "memory"),
        ])
        .create()
}

#[laravel::test(app = app_with_a_consumer)]
async fn a_refusal_tells_the_client_why(app: Application) -> laravel::Result<()> {
    let response = app.get("/api/limit").await;
    response.assert_status(409);
    let refused = response.json();
    assert_eq!(refused["code"], "setting_missing");
    assert_eq!(refused["setting"], "follow_up_tolerance_days");
    assert!(refused["message"].is_string());

    let numbers = [("follow_up_tolerance_days".to_owned(), 3)].into();
    let settings = FakeSettings::default();
    settings.numbers.set(numbers);
    app.swap_as(Arc::new(settings) as Arc<dyn Settings>);
    app.get("/api/limit").await.assert_ok().assert_json(json!(3));

    Ok(())
}

/// The application still starts, so one unfinished flow can't take the others down.
#[laravel::test(app = app_with_a_consumer_on_staging)]
async fn a_fake_never_answers_real_people(app: Application) {
    app.get("/api/usable")
        .await
        .assert_status(500)
        .assert_error::<NotConnected>();
}
