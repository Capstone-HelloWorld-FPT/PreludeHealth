use app::models::{
    Assignment, CallTask, CallTaskKind, CancelReason, OrderKind, OrderStatus, SessionStatus, TherapyOrder,
    TherapySession, TherapyType, Visit, VisitStatus,
};
use app::port::bookings::Bookings;
use app::port::caregivers::CaregiverGroup;
use app::port::shifts::HeldSlot;
use app::services::bookings::planned::alert_missing_shifts;
use app::services::permissions::Permission;
use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{Uuid, uuid7};
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, doctor, person, staff, therapist};

fn at(slot: &HeldSlot) -> Value {
    json!({ "shift_id": slot.shift_id, "starts_at": slot.starts_at })
}

fn visit(case: &Treated, time: &Value) -> Value {
    let mut body = json!({
        "client_key": uuid7(),
        "patient_id": case.patient.id,
        "episode_id": case.episode,
        "kind": "follow_up",
    });
    body.as_object_mut().unwrap().extend(time.as_object().unwrap().clone());
    body
}

fn clinic_with_numbers(app: &Application) -> Clinic {
    let clinic = Clinic::open(app);
    clinic.set_number("follow_up_tolerance_days", 3);
    clinic.set_number("late_change_hours", 24);

    clinic
}

async fn booked(clinic: &Clinic, case: &Treated, hours: i64) -> laravel::Result<(Uuid, HeldSlot)> {
    let slot = clinic.open_slot(&case.doctor, hours).await?;
    let answer = clinic
        .post(&case.doctor, "/api/visits", visit(case, &at(&slot)))
        .await?
        .ok();

    Ok((answer["visit"]["id"].as_str().unwrap().parse()?, slot))
}

/// Another patient in treatment, with the same main doctor.
async fn with_doctor_of(clinic: &Clinic, case: &Treated) -> laravel::Result<Treated> {
    let other = Treated::new(clinic).await?;
    let assignment = Assignment::query().filter(Assignment::episode_id.eq(other.episode));
    update!(assignment {
        doctor_id: case.doctor.id
    })
    .await?;

    Ok(other)
}

async fn wait_for_visit(clinic: &Clinic, who: &Treated, from: &str, until: &str) -> laravel::Result<()> {
    let mut entry = json!({ "client_key": uuid7(), "patient_id": who.patient.id, "kind": "visit" });
    entry["wanted_from"] = json!(from);
    entry["wanted_until"] = json!(until);
    clinic.post(&who.account, "/api/slot-waitlist", entry).await?.ok();

    Ok(())
}

/// Whom the reception has to phone about a free slot. Asking closes those calls.
async fn called() -> laravel::Result<Vec<Uuid>> {
    let open = || CallTask::query().filter(CallTask::kind.eq(CallTaskKind::SlotFree) & CallTask::done_at.is_null());
    let patients = open().pluck(CallTask::patient_id).await?;
    let calls = open();
    update!(calls {
        done_at: laravel::now()
    })
    .await?;

    Ok(patients)
}

async fn calls(kind: CallTaskKind) -> laravel::Result<i64> {
    let count = CallTask::query()
        .filter(CallTask::kind.eq(kind) & CallTask::done_at.is_null())
        .count()
        .await?;

    Ok(i64::try_from(count)?)
}

async fn session(case: &Treated, clinic: &Clinic, who: i64, hours: i64) -> laravel::Result<TherapySession> {
    let order = match TherapyOrder::query().first().await? {
        Some(order) => order,
        None => {
            create!(TherapyOrder {
                episode_id: case.episode,
                doctor_id: case.doctor.id,
                kind: OrderKind::Therapy,
                skill: TherapyType::Physical,
                status: OrderStatus::Assigned,
            })
            .await?
        }
    };
    let account = app::models::Account::find_or_fail(who).await?;
    let slot = clinic.open_slot(&account, hours).await?;

    create!(TherapySession {
        episode_id: case.episode,
        order_id: order.id,
        therapist_id: who,
        shift_id: slot.shift_id,
        starts_at: slot.starts_at,
        ends_at: slot.ends_at,
        status: SessionStatus::Booked,
        created_by: case.doctor.id,
    })
    .await
}

#[laravel::test]
async fn a_visit_takes_a_slot_of_the_main_doctor(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let slot = clinic.open_slot(&case.doctor, 72).await?;
    let other = clinic.open_slot(&doctor().await?, 72).await?;

    clinic
        .post(&case.doctor, "/api/visits", visit(&case, &at(&slot)))
        .await?
        .conflict("setting_missing");
    clinic.set_number("follow_up_tolerance_days", 3);
    clinic
        .post(&person().await?, "/api/visits", visit(&case, &at(&slot)))
        .await?
        .refused(403);
    clinic
        .post(&case.doctor, "/api/visits", visit(&case, &at(&other)))
        .await?
        .refused(422);
    let taken = json!({ "shift_id": slot.shift_id, "starts_at": slot.ends_at });
    clinic
        .post(&case.doctor, "/api/visits", visit(&case, &taken))
        .await?
        .conflict("slot_full");
    let body = visit(&case, &at(&slot));
    let first = clinic.post(&case.doctor, "/api/visits", body.clone()).await?.ok();
    let again = clinic.post(&case.doctor, "/api/visits", body).await?.ok();

    assert_eq!(first, again);
    assert_eq!(first["visit"]["status"], "booked");
    assert!(clinic.told(&case.account).contains(&"visit.changed"));
    let day = &slot.starts_at.to_string()[..10];
    let next_day = &slot.starts_at.plus(24.hours()).to_string()[..10];
    let url = format!("/api/visits?from={day}&to={next_day}");
    let seen = clinic.get(&case.doctor, &url).await?.ok();
    assert_eq!(seen["visits"].as_array().unwrap().len(), 1);
    let unrelated = clinic.get(&doctor().await?, &url).await?.ok();
    assert_eq!(unrelated["visits"], json!([]));

    Ok(())
}

#[laravel::test]
async fn a_planned_week_waits_for_a_shift_and_the_head_hears_when_none_comes(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let head = doctor().await?;
    clinic.appoint_head(&head);
    let day = laravel::now().timestamp().plus((24 * 40).hours()).to_string();
    let planned = clinic
        .post(
            &case.doctor,
            "/api/visits",
            visit(&case, &json!({ "planned_week": &day[..10] })),
        )
        .await?
        .ok();
    assert_eq!(planned["visit"]["status"], "planned");
    let alerts = |who| {
        clinic
            .told(who)
            .iter()
            .filter(|kind| **kind == "visit.no_shift")
            .count()
    };

    clinic.set_number("follow_up_plan_alert_days", 14);
    alert_missing_shifts().await?;
    assert_eq!(alerts(&head), 0);
    app.travel(30.days());
    alert_missing_shifts().await?;
    alert_missing_shifts().await?;
    assert_eq!((alerts(&head), alerts(&case.doctor)), (1, 1));

    let bookings = app.resolve::<dyn Bookings>().await;
    let doctor_id = case.doctor.id;
    db::transaction(async |_| bookings.shift_confirmed(doctor_id, day[..10].parse()?).await).await?;
    assert_eq!(calls(CallTaskKind::BookPlanned).await?, 1);
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let slot = clinic.open_slot(&case.doctor, 24 * 10).await?;
    let url = format!("/api/visits/{}", planned["visit"]["id"].as_str().unwrap());
    let moved = clinic.patch(&desk, &url, at(&slot)).await?.ok();
    assert_eq!(moved["visit"]["status"], "booked");
    assert_eq!(calls(CallTaskKind::BookPlanned).await?, 0);

    Ok(())
}

#[laravel::test]
async fn a_covering_doctor_sees_the_patient_once_and_no_answer_keeps_the_day(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let covering = doctor().await?;
    let (id, slot) = booked(&clinic, &case, 72).await?;
    let url = format!("/api/visits/{id}");
    let body = json!({ "doctor_id": covering.id });

    clinic
        .put(&desk, &format!("{url}/covering-doctor"), body.clone())
        .await?
        .conflict("shift_not_confirmed");
    clinic
        .put(&desk, &format!("{url}/patient-choice"), json!({ "choice": "keep_day" }))
        .await?
        .conflict("wrong_state");
    clinic.open_slot(&covering, 72).await?;
    let mut slots = clinic.shifts.free_slots.get();
    slots.last_mut().unwrap().starts_at = slot.starts_at;
    clinic.shifts.free_slots.set(slots);
    let covered = clinic.put(&desk, &format!("{url}/covering-doctor"), body).await?.ok();
    assert_eq!(covered["visit"]["doctor"]["id"], case.doctor.id);
    assert_eq!(covered["visit"]["patient_choice"], "waiting");
    assert!(clinic.told(&case.account).contains(&"visit.choose_day"));
    assert_eq!(calls(CallTaskKind::ChooseDay).await?, 0);

    // The record opens to the covering doctor only while the patient is there...
    let roadmap = format!("/api/episodes/{}/roadmap-versions", case.episode);
    clinic.get(&covering, &roadmap).await?.refused(403);
    clinic
        .put(&desk, &format!("{url}/check-in"), json!({}))
        .await?
        .conflict("wrong_state");
    app.travel_to(slot.starts_at);
    let arrived = clinic.put(&desk, &format!("{url}/check-in"), json!({})).await?.ok();
    assert_eq!(arrived["visit"]["status"], "checked_in");
    assert_eq!(arrived["visit"]["patient_choice"], "keep_day");

    Ok(())
}

#[laravel::test]
async fn the_desk_phones_a_patient_without_the_application(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    clinic.consents.agreed.set(Vec::new());
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let covering = doctor().await?;
    let (id, slot) = booked(&clinic, &case, 72).await?;
    clinic.open_slot(&covering, 72).await?;
    let mut slots = clinic.shifts.free_slots.get();
    slots.last_mut().unwrap().starts_at = slot.starts_at;
    clinic.shifts.free_slots.set(slots);
    clinic
        .put(
            &desk,
            &format!("/api/visits/{id}/covering-doctor"),
            json!({ "doctor_id": covering.id }),
        )
        .await?
        .ok();

    clinic.get(&case.doctor, "/api/call-tasks").await?.refused(403);
    let listed = clinic.get(&desk, "/api/call-tasks").await?.ok();
    let choose = listed["call_tasks"]
        .as_array()
        .unwrap()
        .iter()
        .find(|it| it["kind"] == "choose_day")
        .unwrap();
    assert_eq!(choose["visit_id"], id.to_string());
    let url = format!("/api/call-tasks/{}/result", choose["id"].as_str().unwrap());
    let done = clinic
        .put(&desk, &url, json!({ "result": "Người bệnh giữ ngày" }))
        .await?
        .ok();
    assert_eq!(done["call_task"]["result"], "Người bệnh giữ ngày");
    let chosen = clinic
        .put(
            &desk,
            &format!("/api/visits/{id}/patient-choice"),
            json!({ "choice": "keep_day" }),
        )
        .await?
        .ok();
    assert_eq!(chosen["visit"]["patient_choice"], "keep_day");
    assert!(clinic.told(&covering).contains(&"visit.covering"));

    Ok(())
}

#[laravel::test]
async fn a_shift_change_lists_the_bookings_and_cancels_none(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let (id, slot) = booked(&clinic, &case, 72).await?;
    let covering = doctor().await?;
    clinic.open_slot(&covering, 72).await?;
    let mut slots = clinic.shifts.free_slots.get();
    slots.last_mut().unwrap().starts_at = slot.starts_at;
    clinic.shifts.free_slots.set(slots);
    let bookings = app.resolve::<dyn Bookings>().await;

    let same = bookings
        .affected_by(slot.shift_id, slot.starts_at, slot.ends_at)
        .await?;
    assert_eq!(same, []);
    let affected = bookings
        .affected_by(slot.shift_id, slot.starts_at, slot.starts_at)
        .await?;
    assert_eq!(affected.len(), 1);
    assert_eq!(affected[0].possible_covers, [covering.id]);
    let shift = slot.shift_id;
    db::transaction(async |_| bookings.ask_to_rebook(shift).await).await?;
    assert_eq!(calls(CallTaskKind::Rebook).await?, 1);
    assert_eq!(Visit::find_or_fail(id).await?.status, VisitStatus::Booked);

    Ok(())
}

#[laravel::test]
async fn patients_move_a_visit_in_time_and_near_the_chosen_day(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let caregiver = person().await?;
    clinic
        .caregivers
        .granted
        .set(vec![(caregiver.id, case.patient.id, CaregiverGroup::Schedule)]);
    let (id, old) = booked(&clinic, &case, 72).await?;
    let (near, far) = (
        clinic.open_slot(&case.doctor, 96).await?,
        clinic.open_slot(&case.doctor, 24 * 9).await?,
    );
    let url = format!("/api/visits/{id}");

    clinic.patch(&caregiver, &url, at(&near)).await?.refused(403);
    clinic
        .patch(&case.account, &url, at(&far))
        .await?
        .conflict("outside_tolerance");
    // Nothing fits: the old booking stays and the patient waits for another slot...
    let day = |slot: &HeldSlot| slot.starts_at.to_string()[..10].to_owned();
    let entry = clinic
        .post(
            &case.account,
            "/api/slot-waitlist",
            json!({
                "client_key": uuid7(),
                "patient_id": case.patient.id,
                "kind": "visit",
                "wanted_from": day(&old),
                "wanted_until": day(&far),
            }),
        )
        .await?
        .ok();
    assert_eq!(Visit::find_or_fail(id).await?.status, VisitStatus::Booked);
    clinic.get(&case.account, "/api/slot-waitlist").await?.refused(403);
    let waiting = clinic.get(&desk, "/api/slot-waitlist").await?.ok();
    assert_eq!(waiting["entries"][0]["id"], entry["entry"]["id"]);
    let leave = format!("/api/slot-waitlist/{}", entry["entry"]["id"].as_str().unwrap());
    clinic.delete(&case.account, &leave).await?.ok();

    let first = clinic.patch(&case.account, &url, at(&near)).await?.ok();
    let again = clinic.patch(&case.account, &url, at(&near)).await?.ok();
    assert_eq!(first, again);
    assert_eq!(first["visit"]["id"], id.to_string());
    let moved = Visit::find_or_fail(id).await?;
    let kept = Visit::find_or_fail(moved.replaces_visit_id.unwrap()).await?;
    assert_eq!(kept.cancel_reason, Some(CancelReason::Rescheduled));
    assert_eq!(kept.shift_id, Some(old.shift_id));
    // Moving it twice keeps both old times...
    clinic.patch(&desk, &url, at(&old)).await?.ok();
    let second = Visit::find_or_fail(id).await?;
    let copy = Visit::find_or_fail(second.replaces_visit_id.unwrap()).await?;
    assert_eq!(copy.replaces_visit_id, Some(kept.id));

    for (account, may_change) in [(&case.account, true), (&caregiver, false)] {
        let url = format!("/api/me/appointments?patient_id={}", case.patient.id);
        let mine = clinic.get(account, &url).await?.ok();
        assert_eq!(mine["appointments"].as_array().unwrap().len(), 1);
        assert_eq!(mine["appointments"][0]["may_change"], may_change);
    }

    app.travel(50.hours());
    let late = json!({ "reason": "busy" });
    clinic
        .put(&case.account, &format!("{url}/cancellation"), late.clone())
        .await?
        .conflict("too_late");
    clinic.put(&desk, &format!("{url}/cancellation"), late).await?.ok();

    Ok(())
}

#[laravel::test]
async fn cancelling_frees_the_slot_for_whoever_waits(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let (case, waiting, stranger) = (
        Treated::new(&clinic).await?,
        Treated::new(&clinic).await?,
        Treated::new(&clinic).await?,
    );
    let doctors = Assignment::query().filter(Assignment::episode_id.eq(waiting.episode));
    update!(doctors {
        doctor_id: case.doctor.id
    })
    .await?;
    let (id, slot) = booked(&clinic, &case, 72).await?;
    let day = &slot.starts_at.to_string()[..10];
    let next_day = &slot.starts_at.plus(24.hours()).to_string()[..10];
    for who in [&stranger, &waiting, &case] {
        wait_for_visit(&clinic, who, day, next_day).await?;
    }
    let url = format!("/api/visits/{id}/cancellation");

    clinic
        .put(&case.account, &url, json!({ "reason": "clinic_problem" }))
        .await?
        .refused(422);
    let first = clinic
        .put(&case.account, &url, json!({ "reason": "health", "note": "Sốt" }))
        .await?
        .ok();
    let again = clinic
        .put(&case.account, &url, json!({ "reason": "health", "note": "Sốt" }))
        .await?
        .ok();

    assert_eq!(first, again);
    assert_eq!(first["visit"]["status"], "cancelled");
    // Another doctor's patient can't take this slot, and whoever left it doesn't want it...
    assert_eq!(called().await?, [waiting.patient.id]);
    clinic
        .patch(&case.account, &format!("/api/visits/{id}"), at(&slot))
        .await?
        .conflict("wrong_state");

    Ok(())
}

#[laravel::test]
async fn the_doctor_hears_after_several_cancelled_sessions_in_a_row(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    clinic.set_number("missed_sessions_limit", 3);
    let case = Treated::new(&clinic).await?;
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    let mut sessions = Vec::new();
    for days in 2..6 {
        sessions.push(session(&case, &clinic, physiotherapist.id, days * 24).await?);
    }
    let heard = || clinic.told(&case.doctor).contains(&"session.cancelled_repeatedly");
    let cancel = async |index: usize, who, reason: &str| -> laravel::Result<()> {
        let url = format!("/api/therapy-sessions/{}/cancellation", sessions[index].id);
        clinic.put(who, &url, json!({ "reason": reason })).await?.ok();
        Ok(())
    };

    // The clinic's own fault doesn't count, and doesn't break the run either...
    cancel(0, &case.account, "busy").await?;
    cancel(1, &desk, "clinic_problem").await?;
    cancel(2, &case.account, "busy").await?;
    assert!(!heard());
    assert_eq!(calls(CallTaskKind::AskWhyCancelled).await?, 0);
    cancel(3, &case.account, "transport").await?;
    assert!(heard());
    assert_eq!(calls(CallTaskKind::AskWhyCancelled).await?, 1);

    Ok(())
}

#[laravel::test]
async fn a_session_moves_to_a_slot_of_the_therapist_and_stopping_the_episode_cancels_the_rest(
    app: Application,
) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    let session = session(&case, &clinic, physiotherapist.id, 48).await?;
    let own = clinic.open_slot(&physiotherapist, 72).await?;
    let foreign = clinic.open_slot(&therapist(TherapyType::Physical).await?, 72).await?;
    let url = format!("/api/therapy-sessions/{}", session.id);

    clinic.patch(&case.account, &url, at(&foreign)).await?.refused(422);
    let moved = clinic.patch(&case.account, &url, at(&own)).await?.ok();
    assert_eq!(moved["session"]["id"], session.id.to_string());
    let now = TherapySession::find_or_fail(session.id).await?;
    assert_eq!(now.shift_id, own.shift_id);
    let old = TherapySession::find_or_fail(now.replaces_session_id.unwrap()).await?;
    assert_eq!(old.cancel_reason, Some(CancelReason::Rescheduled));

    let (visit, _) = booked(&clinic, &case, 72).await?;
    let bookings = app.resolve::<dyn Bookings>().await;
    let shift = now.shift_id;
    db::transaction(async |_| bookings.ask_to_rebook(shift).await).await?;
    assert_eq!(calls(CallTaskKind::Rebook).await?, 1);
    let episode = case.episode;
    let cancelled = db::transaction(async |_| bookings.cancel_upcoming(episode, "Đóng đợt").await).await?;
    assert_eq!(cancelled, 2);
    // Nobody phones about a booking that is gone...
    assert_eq!(calls(CallTaskKind::Rebook).await?, 0);
    assert_eq!(Visit::find_or_fail(visit).await?.status, VisitStatus::Cancelled);
    assert_eq!(
        TherapySession::find_or_fail(session.id).await?.cancel_reason,
        Some(CancelReason::TreatmentStopped)
    );

    Ok(())
}

/// Too close to the visit for the application, "another day" still has to reach the reception.
#[laravel::test]
async fn asking_for_another_day_at_the_last_minute_becomes_a_call(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let covering = doctor().await?;
    let (id, slot) = booked(&clinic, &case, 20).await?;
    clinic.open_slot(&covering, 20).await?;
    let later = clinic.open_slot(&case.doctor, 44).await?;
    let mut slots = clinic.shifts.free_slots.get();
    slots[1].starts_at = slot.starts_at;
    clinic.shifts.free_slots.set(slots);
    let url = format!("/api/visits/{id}");

    let body = json!({ "doctor_id": covering.id });
    clinic.put(&desk, &format!("{url}/covering-doctor"), body).await?.ok();
    assert_eq!(calls(CallTaskKind::ChooseDay).await?, 1);
    let body = json!({ "choice": "reschedule" });
    clinic
        .put(&case.account, &format!("{url}/patient-choice"), body)
        .await?
        .ok();
    assert_eq!(calls(CallTaskKind::ChooseDay).await?, 0);
    clinic
        .patch(&case.account, &url, at(&later))
        .await?
        .conflict("too_late");
    assert_eq!(calls(CallTaskKind::Rebook).await?, 1);

    // The covering doctor hears that they aren't needed any more...
    let told = clinic.told(&covering).len();
    clinic.patch(&desk, &url, at(&later)).await?.ok();
    assert_eq!(calls(CallTaskKind::Rebook).await?, 0);
    assert_eq!(clinic.told(&covering).len(), told + 1);

    Ok(())
}

#[laravel::test]
async fn a_week_that_already_has_a_shift_goes_to_the_reception_at_once(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    clinic.set_number("follow_up_plan_alert_days", 14);
    let case = Treated::new(&clinic).await?;
    let slot = clinic.open_slot(&case.doctor, 24 * 9).await?;
    let week = json!({ "planned_week": &slot.starts_at.to_string()[..10] });

    clinic
        .post(&case.doctor, "/api/visits", visit(&case, &week))
        .await?
        .ok();
    alert_missing_shifts().await?;

    assert_eq!(calls(CallTaskKind::BookPlanned).await?, 1);
    assert!(!clinic.told(&case.doctor).contains(&"visit.no_shift"));

    Ok(())
}

#[laravel::test]
async fn moving_away_or_stopping_the_episode_opens_the_slot_as_well(app: Application) -> laravel::Result<()> {
    let clinic = clinic_with_numbers(&app);
    let case = Treated::new(&clinic).await?;
    let waiting = with_doctor_of(&clinic, &case).await?;
    let day = |hours: i64| laravel::now().timestamp().plus(hours.hours()).to_string()[..10].to_owned();
    wait_for_visit(&clinic, &waiting, &day(24), &day(120)).await?;
    let desk = staff(&[Permission::AppointmentsManage]).await?;
    let (moved, early) = booked(&clinic, &case, 73).await?;
    let late = clinic.open_slot(&case.doctor, 74).await?;
    assert_eq!(called().await?, [] as [Uuid; 0]);
    clinic
        .patch(&desk, &format!("/api/visits/{moved}"), at(&late))
        .await?
        .ok();
    assert_eq!(called().await?, [waiting.patient.id]);
    clinic
        .patch(&desk, &format!("/api/visits/{moved}"), at(&early))
        .await?
        .ok();
    let bookings = app.resolve::<dyn Bookings>().await;
    let episode = case.episode;
    db::transaction(async |_| bookings.cancel_upcoming(episode, "Đóng đợt").await).await?;
    assert_eq!(called().await?, [waiting.patient.id]);

    Ok(())
}
