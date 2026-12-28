use app::models::{
    AccessLog, Account, AccountStatus, Assignment, CallTask, CallTaskKind, Doctor, Proposal, ProposalStatus,
    RoadmapVersion, TherapyOrder, Visit, VisitStatus,
};
use app::port::heads::Head;
use app::services::permissions::Permission;
use laravel::db;
use laravel::model::update;
use laravel::prelude::*;
use laravel::str::uuid7;
use laravel::testing::prelude::*;
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, doctor, staff};

struct Change {
    desk: Account,
    head: Account,
    new: Account,
    url: String,
}

impl Change {
    async fn ask(clinic: &Clinic, case: &Treated) -> laravel::Result<Self> {
        let desk = staff(&[Permission::AppointmentsStaffAssign, Permission::AppointmentsManage]).await?;
        let (head, new) = (doctor().await?, doctor().await?);
        clinic.appoint_head(&head);
        let answer = clinic
            .post(
                &desk,
                &format!("/api/episodes/{}/doctor-change-requests", case.episode),
                json!({ "client_key": uuid7(), "doctor_id": new.id, "reason": "Người bệnh muốn đổi" }),
            )
            .await?
            .ok();
        assert_eq!(answer["request"]["status"], "pending");
        let id = answer["request"]["id"].as_str().unwrap();

        Ok(Self {
            desk,
            head,
            new,
            url: format!("/api/assignment-requests/{id}"),
        })
    }

    async fn hand_over(&self, clinic: &Clinic, writer: &Account) -> laravel::Result<()> {
        let body = json!({ "handover_note": "Theo dõi huyết áp" });
        clinic.put(writer, &format!("{}/handover", self.url), body).await?.ok();

        Ok(())
    }
}

fn yes() -> Value {
    json!({ "approved": true })
}

async fn main_doctors(case: &Treated) -> laravel::Result<Vec<Option<i64>>> {
    Assignment::query()
        .filter(Assignment::episode_id.eq(case.episode) & Assignment::ended_at.is_null())
        .filter(Assignment::doctor_id.is_not_null())
        .pluck(Assignment::doctor_id)
        .await
}

#[laravel::test]
async fn the_change_needs_a_handover_and_moves_everything_in_one_step(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    clinic.set_number("follow_up_tolerance_days", 3);
    clinic.set_number("evidence_max_days", 14);
    let case = Treated::new(&clinic).await?;
    let change = Change::ask(&clinic, &case).await?;
    let decision = format!("{}/decision", change.url);
    let slot = clinic.open_slot(&case.doctor, 72).await?;
    let visit = |time: Value| {
        let mut body = json!({
            "client_key": uuid7(),
            "patient_id": case.patient.id,
            "episode_id": case.episode,
            "kind": "follow_up",
        });
        body.as_object_mut().unwrap().extend(time.as_object().unwrap().clone());
        body
    };
    let booked = visit(json!({ "shift_id": slot.shift_id, "starts_at": slot.starts_at }));
    let booked = clinic.post(&case.doctor, "/api/visits", booked).await?.ok();
    let later = laravel::now().timestamp().plus((24 * 60).hours()).to_string();
    let planned = visit(json!({ "planned_week": &later[..10] }));
    let planned = clinic.post(&case.doctor, "/api/visits", planned).await?.ok();

    clinic.put(&change.desk, &decision, yes()).await?.refused(403);
    clinic
        .put(&change.head, &decision, yes())
        .await?
        .conflict("handover_required");
    clinic
        .put(
            &change.head,
            &format!("{}/handover", change.url),
            json!({ "handover_note": "x" }),
        )
        .await?
        .refused(403);
    change.hand_over(&clinic, &case.doctor).await?;
    let first = clinic.put(&change.head, &decision, yes()).await?.ok();
    let again = clinic.put(&change.head, &decision, yes()).await?.ok();

    assert_eq!(first, again);
    assert_eq!(first["request"]["status"], "approved");
    assert_eq!(main_doctors(&case).await?, [Some(change.new.id)]);
    // The old doctor is out, the new one in, without waiting for a new sign-in...
    clinic.get(&case.doctor, &change.url).await?.refused(403);
    let seen = clinic.get(&change.new, &change.url).await?.ok();
    assert_eq!(seen["handover_note"], "Theo dõi huyết áp");
    // The desk hears about the change but not what the handover says...
    clinic.get(&change.desk, &change.url).await?.refused(403);
    let listed = clinic.get(&change.desk, "/api/assignment-requests").await?.ok();
    assert_eq!(listed["requests"][0]["has_handover"], true);
    // The planned visit moves along; the booked one stays until the desk finds another time...
    let find = |answer: &Value| answer["visit"]["id"].as_str().unwrap().parse::<laravel::str::Uuid>();
    assert_eq!(Visit::find_or_fail(find(&planned)?).await?.doctor_id, change.new.id);
    let booked = Visit::find_or_fail(find(&booked)?).await?;
    assert_eq!(booked.doctor_id, case.doctor.id);
    let call = CallTask::query()
        .filter(CallTask::visit_id.eq(booked.id) & CallTask::kind.eq(CallTaskKind::Rebook))
        .count()
        .await?;
    assert_eq!(call, 1);
    for account in [&case.account, &change.new, &case.doctor, &change.desk] {
        assert!(clinic.told(account).contains(&"doctor_change.approved"));
    }

    Ok(())
}

#[laravel::test]
async fn the_second_approver_decides_when_the_head_is_the_old_doctor(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let change = Change::ask(&clinic, &case).await?;
    clinic.appoint_head(&case.doctor);
    let second = doctor().await?;
    clinic.heads.second_approver.set(Some(second.id));
    change.hand_over(&clinic, &case.doctor).await?;
    let decision = format!("{}/decision", change.url);

    clinic.put(&case.doctor, &decision, yes()).await?.refused(403);
    clinic.get(&second, &change.url).await?.ok();
    clinic.put(&second, &decision, yes()).await?.ok();
    assert_eq!(main_doctors(&case).await?, [Some(change.new.id)]);

    Ok(())
}

#[laravel::test]
async fn without_a_second_doctor_the_head_must_say_why(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let change = Change::ask(&clinic, &case).await?;
    clinic.heads.current.set(None::<Head>);
    change.hand_over(&clinic, &case.doctor).await?;
    let decision = format!("{}/decision", change.url);
    clinic
        .put(&change.head, &decision, yes())
        .await?
        .conflict("head_unavailable");

    clinic.appoint_head(&case.doctor);
    clinic.put(&case.doctor, &decision, yes()).await?.refused(422);
    let body = json!({ "approved": true, "reason": "Phòng khám chỉ có một bác sĩ đủ điều kiện" });
    clinic.put(&case.doctor, &decision, body).await?.ok();
    let logged = AccessLog::query()
        .filter(AccessLog::action.eq("SELF_APPROVED_NO_SECOND_PERSON"))
        .count()
        .await?;
    assert_eq!(logged, 1);

    Ok(())
}

#[laravel::test]
async fn a_rejection_keeps_the_doctor_and_the_head_writes_for_one_who_left(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let change = Change::ask(&clinic, &case).await?;
    let mut old = Account::find_or_fail(case.doctor.id).await?;
    update!(old {
        status: AccountStatus::Suspended,
    })
    .await?;
    change.hand_over(&clinic, &change.head).await?;
    let decision = format!("{}/decision", change.url);

    clinic
        .put(&change.head, &decision, json!({ "approved": false }))
        .await?
        .refused(422);
    let body = json!({ "approved": false, "reason": "Đang giữa liệu trình" });
    let rejected = clinic.put(&change.head, &decision, body).await?.ok();
    assert_eq!(rejected["request"]["decision_reason"], "Đang giữa liệu trình");
    assert_eq!(main_doctors(&case).await?, [Some(case.doctor.id)]);
    assert!(clinic.told(&change.desk).contains(&"doctor_change.rejected"));
    clinic
        .put(&change.head, &decision, yes())
        .await?
        .conflict("wrong_state");

    Ok(())
}

#[laravel::test]
async fn a_full_doctor_takes_nobody_and_pending_proposals_follow_the_patient(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let desk = staff(&[Permission::AppointmentsStaffAssign]).await?;
    let full = doctor().await?;
    let mut limits = Doctor::find_or_fail(full.id).await?;
    update!(limits { max_patients: 0_i16 }).await?;
    clinic
        .post(
            &desk,
            &format!("/api/episodes/{}/doctor-change-requests", case.episode),
            json!({ "client_key": uuid7(), "doctor_id": full.id, "reason": "Đổi" }),
        )
        .await?
        .conflict("doctor_full");

    let change = Change::ask(&clinic, &case).await?;
    let proposal = crate::proposals::send_roadmap_change(&clinic, &case).await?;
    change.hand_over(&clinic, &case.doctor).await?;
    clinic
        .put(&change.head, &format!("{}/decision", change.url), yes())
        .await?
        .ok();

    assert_eq!(Proposal::find_or_fail(proposal).await?.doctor_id, change.new.id);
    let seen = clinic.get(&change.new, "/api/proposals?status=pending").await?.ok();
    assert_eq!(seen["proposals"][0]["id"], proposal.to_string());
    let gone = clinic.get(&case.doctor, "/api/proposals").await?.ok();
    assert_eq!(gone["proposals"], json!([]));

    Ok(())
}

/// Every step that writes a log joins the log's transaction, so without the log nothing changes.
#[laravel::test]
async fn a_step_whose_log_cannot_be_written_changes_nothing(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    clinic.set_number("follow_up_tolerance_days", 3);
    let case = Treated::new(&clinic).await?;
    let proposal = crate::proposals::send_roadmap_change(&clinic, &case).await?;
    let change = Change::ask(&clinic, &case).await?;
    change.hand_over(&clinic, &case.doctor).await?;
    let slot = clinic.open_slot(&case.doctor, 72).await?;
    let time = json!({ "shift_id": slot.shift_id, "starts_at": slot.starts_at });
    let mut visit = json!({ "client_key": uuid7(), "patient_id": case.patient.id, "episode_id": case.episode });
    visit["kind"] = json!("follow_up");
    visit["shift_id"] = time["shift_id"].clone();
    visit["starts_at"] = time["starts_at"].clone();
    let booked = clinic.post(&case.doctor, "/api/visits", visit).await?.ok();
    let id: laravel::str::Uuid = booked["visit"]["id"].as_str().unwrap().parse()?;
    db::query!("ALTER TABLE access_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;

    for (who, url, body) in [
        (&change.head, format!("{}/decision", change.url), yes()),
        (
            &case.doctor,
            format!("/api/proposals/{proposal}/decision"),
            json!({ "accepted": true }),
        ),
        (
            &case.doctor,
            format!("/api/visits/{id}/cancellation"),
            json!({ "reason": "busy" }),
        ),
    ] {
        clinic.fail(who, &url, body).await?;
    }
    let order = json!({ "client_key": uuid7(), "kind": "assessment", "skill": "physical" });
    let token = app::services::jwt::issue_tokens(&case.doctor, None).await?.access_token;
    app.post(format!("/api/episodes/{}/therapy-orders", case.episode))
        .token(&token)
        .json(order)
        .await
        .assert_status(500);

    assert_eq!(main_doctors(&case).await?, [Some(case.doctor.id)]);
    assert_eq!(Proposal::find_or_fail(proposal).await?.status, ProposalStatus::Pending);
    assert_eq!(RoadmapVersion::query().count().await?, 1);
    assert_eq!(Visit::find_or_fail(id).await?.status, VisitStatus::Booked);
    assert_eq!(TherapyOrder::query().count().await?, 0);

    Ok(())
}
