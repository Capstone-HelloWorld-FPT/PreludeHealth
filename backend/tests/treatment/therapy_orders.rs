use app::models::{
    Account, Assignment, CallTask, CallTaskKind, OrderKind, OrderStatus, SessionStatus, TherapyOrder, TherapySession,
    TherapyType,
};
use app::port::settings::{Choices, TherapistAssigner};
use app::port::shifts::HeldSlot;
use app::services::permissions::Permission;
use app::services::staffing::orders::remind_waiting;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::uuid7;
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, person, staff, technique, therapist};

fn order(kind: &str) -> Value {
    json!({ "client_key": uuid7(), "kind": kind, "skill": "physical", "session_count": 10 })
}

async fn place(clinic: &Clinic, case: &Treated, kind: &str) -> laravel::Result<String> {
    let url = format!("/api/episodes/{}/therapy-orders", case.episode);
    let answer = clinic.post(&case.doctor, &url, order(kind)).await?.ok();

    Ok(answer["order"]["id"].as_str().unwrap().to_owned())
}

/// The same therapist also has a speech session with the patient, which changing the other skill must leave alone.
async fn also_treats_speech(case: &Treated, therapist: &Account, slot: &HeldSlot) -> laravel::Result<()> {
    let speech = create!(TherapyOrder {
        episode_id: case.episode,
        doctor_id: case.doctor.id,
        kind: OrderKind::Therapy,
        skill: TherapyType::Speech,
        status: OrderStatus::Assigned,
    })
    .await?;
    create!(TherapySession {
        episode_id: case.episode,
        order_id: speech.id,
        therapist_id: therapist.id,
        shift_id: slot.shift_id,
        starts_at: slot.ends_at,
        ends_at: slot.ends_at.plus(30.minutes()),
        status: SessionStatus::Booked,
        created_by: case.doctor.id,
    })
    .await?;

    Ok(())
}

#[laravel::test]
async fn only_the_main_doctor_orders_and_therapy_waits_for_an_approved_roadmap(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let url = format!("/api/episodes/{}/therapy-orders", case.episode);
    let desk = staff(&[Permission::AppointmentsStaffAssign]).await?;

    clinic.post(&desk, &url, order("therapy")).await?.refused(403);
    clinic
        .post(&case.doctor, &url, order("therapy"))
        .await?
        .conflict("roadmap_not_approved");
    place(&clinic, &case, "assessment").await?;

    case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let body = order("therapy");
    let first = clinic.post(&case.doctor, &url, body.clone()).await?.ok();
    let again = clinic.post(&case.doctor, &url, body).await?.ok();
    assert_eq!(first, again);
    assert_eq!(first["order"]["status"], "waiting");
    // Nobody works yet, so the doctor hears that the order waits...
    assert!(clinic.told(&case.doctor).contains(&"therapy_order.waiting"));

    let seen = clinic
        .get(&desk, "/api/therapy-orders?status=waiting&limit=1")
        .await?
        .ok();
    assert_eq!(seen["orders"].as_array().unwrap().len(), 1);
    let next = seen["next_cursor"].as_str().unwrap();
    let rest = clinic
        .get(
            &desk,
            &format!("/api/therapy-orders?status=waiting&limit=1&cursor={next}"),
        )
        .await?
        .ok();
    assert_ne!(rest["orders"][0]["id"], seen["orders"][0]["id"]);
    let nothing = clinic.get(&person().await?, "/api/therapy-orders").await?.ok();
    assert_eq!(nothing["orders"], json!([]));

    Ok(())
}

#[laravel::test]
async fn candidates_have_the_skill_and_a_free_slot_with_the_preferred_one_first(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let desk = staff(&[Permission::AppointmentsStaffAssign]).await?;
    let (first, preferred, off_duty) = (
        therapist(TherapyType::Physical).await?,
        therapist(TherapyType::Physical).await?,
        therapist(TherapyType::Physical).await?,
    );
    let speech = therapist(TherapyType::Speech).await?;
    for account in [&first, &preferred, &speech] {
        clinic.open_slot(account, 48).await?;
    }
    let url = format!("/api/episodes/{}/therapy-orders", case.episode);
    let mut body = order("therapy");
    body["preferred_therapist_id"] = json!(preferred.id);
    let placed = clinic.post(&case.doctor, &url, body).await?.ok();
    let url = format!("/api/therapy-orders/{}", placed["order"]["id"].as_str().unwrap());

    let seen = clinic.get(&desk, &format!("{url}/therapist-candidates")).await?.ok();
    let ids: Vec<&Value> = seen["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .map(|it| &it["therapist"]["id"])
        .collect();
    assert_eq!(ids, [preferred.id, first.id]);

    clinic
        .put(
            &desk,
            &format!("{url}/therapist"),
            json!({ "therapist_id": off_duty.id }),
        )
        .await?
        .conflict("shift_not_confirmed");
    clinic
        .put(&desk, &format!("{url}/therapist"), json!({ "therapist_id": speech.id }))
        .await?
        .refused(422);

    Ok(())
}

#[laravel::test]
async fn the_head_decides_who_assigns_therapists(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let desk = staff(&[Permission::AppointmentsStaffAssign]).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    clinic.open_slot(&physiotherapist, 48).await?;
    let url = format!(
        "/api/therapy-orders/{}/therapist",
        place(&clinic, &case, "therapy").await?
    );
    let body = json!({ "therapist_id": physiotherapist.id });

    clinic.put(&case.doctor, &url, body.clone()).await?.refused(403);
    clinic.settings.choices.set(Choices {
        therapist_assigned_by: TherapistAssigner::MainDoctor,
        ..Choices::default()
    });
    clinic.put(&desk, &url, body.clone()).await?.refused(403);
    let assigned = clinic.put(&case.doctor, &url, body).await?.ok();
    assert_eq!(assigned["order"]["status"], "assigned");

    Ok(())
}

#[laravel::test]
async fn one_therapist_per_skill_changes_in_one_step_after_the_handover(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let desk = staff(&[Permission::AppointmentsStaffAssign]).await?;
    let (old, new) = (
        therapist(TherapyType::Physical).await?,
        therapist(TherapyType::Physical).await?,
    );
    let slot = clinic.open_slot(&old, 48).await?;
    clinic.open_slot(&new, 72).await?;
    let id = place(&clinic, &case, "therapy").await?;
    let url = format!("/api/therapy-orders/{id}");
    let choice = |who: i64| json!({ "therapist_id": who });

    let first = clinic
        .put(&desk, &format!("{url}/therapist"), choice(old.id))
        .await?
        .ok();
    let again = clinic
        .put(&desk, &format!("{url}/therapist"), choice(old.id))
        .await?
        .ok();
    assert_eq!(first, again);
    assert_eq!(first["order"]["therapist"]["id"], old.id);
    clinic
        .put(&desk, &format!("{url}/therapist"), choice(new.id))
        .await?
        .conflict("already_assigned");
    let session = create!(TherapySession {
        episode_id: case.episode,
        order_id: id.parse::<laravel::str::Uuid>()?,
        therapist_id: old.id,
        shift_id: slot.shift_id,
        starts_at: slot.starts_at,
        ends_at: slot.ends_at,
        status: SessionStatus::Booked,
        created_by: desk.id,
    })
    .await?;

    also_treats_speech(&case, &old, &slot).await?;

    let change = json!({ "client_key": uuid7(), "therapist_id": new.id, "reason": "KTV nghỉ dài ngày" });
    let changes_url = format!("{url}/therapist-changes");
    clinic
        .post(&desk, &changes_url, change.clone())
        .await?
        .conflict("handover_required");
    clinic
        .put(
            &old,
            &format!("{url}/handover"),
            json!({ "handover_note": "Tập đứng còn yếu" }),
        )
        .await?
        .ok();
    let changed = clinic.post(&desk, &changes_url, change).await?.ok();

    assert_eq!(changed["order"]["therapist"]["id"], new.id);
    let open = Assignment::query()
        .filter(Assignment::therapist_id.is_not_null() & Assignment::ended_at.is_null())
        .count()
        .await?;
    assert_eq!(open, 1);
    // The old therapist is out at once, and the new one reads what they left...
    clinic.get(&old, &format!("{url}/handover")).await?.refused(403);
    let note = clinic.get(&new, &format!("{url}/handover")).await?.ok();
    assert_eq!(note["handover_note"], "Tập đứng còn yếu");
    // Their booked session isn't dropped: the desk finds it another time...
    assert_eq!(
        TherapySession::find_or_fail(session.id).await?.status,
        SessionStatus::Booked
    );
    let calls = CallTask::query().get().await?;
    let calls: Vec<_> = calls.iter().map(|it| (it.kind, it.therapy_session_id)).collect();
    assert_eq!(calls, [(CallTaskKind::Rebook, Some(session.id))]);
    for account in [&new, &case.doctor, &case.account] {
        assert!(clinic.told(account).iter().any(|kind| kind.starts_with("therapist.")));
    }

    Ok(())
}

#[laravel::test]
async fn an_assessment_takes_no_place_and_a_cancelled_order_frees_its_sessions(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let desk = staff(&[Permission::AppointmentsStaffAssign]).await?;
    let (scorer, treating) = (
        therapist(TherapyType::Physical).await?,
        therapist(TherapyType::Physical).await?,
    );
    clinic.open_slot(&scorer, 48).await?;
    let slot = clinic.open_slot(&treating, 48).await?;
    let assessment = place(&clinic, &case, "assessment").await?;
    let therapy = place(&clinic, &case, "therapy").await?;
    for (id, who) in [(&assessment, &scorer), (&therapy, &treating)] {
        clinic
            .put(
                &desk,
                &format!("/api/therapy-orders/{id}/therapist"),
                json!({ "therapist_id": who.id }),
            )
            .await?
            .ok();
    }
    let session = create!(TherapySession {
        episode_id: case.episode,
        order_id: therapy.parse::<laravel::str::Uuid>()?,
        therapist_id: treating.id,
        shift_id: slot.shift_id,
        starts_at: slot.starts_at,
        ends_at: slot.ends_at,
        status: SessionStatus::Booked,
        created_by: desk.id,
    })
    .await?;

    let url = format!("/api/therapy-orders/{therapy}");
    clinic.delete(&case.doctor, &url).await?.ok();
    clinic.delete(&case.doctor, &url).await?.ok();

    let order = TherapyOrder::find_or_fail(therapy.parse::<laravel::str::Uuid>()?).await?;
    assert_eq!(order.status, OrderStatus::Cancelled);
    assert_eq!(
        TherapySession::find_or_fail(session.id).await?.status,
        SessionStatus::Cancelled
    );
    assert!(clinic.told(&treating).contains(&"booking.cancelled"));
    let changed = clinic.told(&case.account);
    assert_eq!(changed.iter().filter(|kind| **kind == "session.changed").count(), 1);
    clinic.get(&treating, &format!("{url}/handover")).await?.refused(403);
    clinic
        .get(&scorer, &format!("/api/therapy-orders/{assessment}/handover"))
        .await?
        .ok();

    Ok(())
}

#[laravel::test]
async fn the_doctor_hears_once_about_an_order_that_waits_too_long(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    place(&clinic, &case, "assessment").await?;
    let heard = || clinic.told(&case.doctor).len();
    let before = heard();

    app.travel(4.days());
    remind_waiting().await?;
    assert_eq!(heard(), before);
    clinic.set_number("waitlist_days", 3);
    remind_waiting().await?;
    remind_waiting().await?;
    assert_eq!(heard(), before + 1);

    Ok(())
}
