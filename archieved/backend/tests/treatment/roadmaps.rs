use app::models::{
    AccessLog, AccessResult, Account, Citation, ItemGroup, RoadmapVersion, RoadmapVersionStatus, Technique,
};
use app::port::caregivers::CaregiverGroup;
use app::port::exercise_fit::FitGroup;
use app::port::settings::Choices;
use app::services::roadmaps::reminders::remind;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, doctor, guideline, person, technique, therapist};

async fn decide(clinic: &Clinic, who: &Account, version: Uuid, body: Value) -> laravel::Result<crate::support::Answer> {
    clinic
        .put(who, &format!("/api/roadmap-versions/{version}/decision"), body)
        .await
}

fn approve() -> Value {
    json!({ "approved": true })
}

#[laravel::test]
async fn the_main_doctor_approves_and_the_patient_side_sees_only_that_version(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let (sit, stand) = (technique("Tập ngồi").await?, technique("Tập đứng").await?);
    let first = case.approved(&clinic, &[sit]).await?;
    clinic.group(&[(sit, FitGroup::Suitable), (stand, FitGroup::Suitable)]);
    let draft = case.draft(&[sit, stand]).await?;
    let url = format!("/api/episodes/{}/roadmap", case.episode);

    let seen = clinic.get(&case.account, &url).await?.ok();
    assert_eq!(seen["roadmap"]["id"], json!(first));
    assert_eq!(seen["is_treatment_agreed"], false);
    let compared = clinic
        .get(&case.doctor, &format!("/api/roadmap-versions/{draft}"))
        .await?
        .ok();
    assert_eq!(compared["changes_from_current"]["added"], json!(["Tập đứng"]));

    let approved = decide(&clinic, &case.doctor, draft, approve()).await?.ok();
    assert_eq!(approved["roadmap"]["approved_by"]["id"], case.doctor.id);
    let logged = AccessLog::query().count().await?;
    let told = clinic.told(&case.account).len();
    let again = decide(&clinic, &case.doctor, draft, approve()).await?.ok();
    assert_eq!(approved, again);
    assert_eq!(AccessLog::query().count().await?, logged);
    assert_eq!(clinic.told(&case.account).len(), told);

    assert_eq!(
        clinic.get(&case.account, &url).await?.ok()["roadmap"]["id"],
        json!(draft)
    );
    let old = RoadmapVersion::find_or_fail(first).await?;
    assert_eq!(old.status, RoadmapVersionStatus::Archived);
    decide(&clinic, &case.doctor, first, approve())
        .await?
        .conflict("wrong_state");

    Ok(())
}

#[laravel::test]
async fn approval_groups_every_exercise_again_and_asks_for_what_only_a_doctor_can_write(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    let draft = case.draft(&[sit]).await?;
    let refusal = async || decide(&clinic, &case.doctor, draft, approve()).await;

    refusal().await?.conflict("missing_data");
    for (group, code) in [
        (FitGroup::MissingData, "missing_data"),
        (FitGroup::NotYet, "exercise_not_allowed"),
        (FitGroup::Locked, "exercise_not_allowed"),
        (FitGroup::Caution, "safety_note_missing"),
    ] {
        clinic.group(&[(sit, group)]);
        refusal().await?.conflict(code);
    }

    clinic.group(&[(sit, FitGroup::Suitable)]);
    let mut item = case.item(draft, sit).await?;
    update!(item { dose: "  " }).await?;
    refusal().await?.conflict("dose_missing");
    update!(item {
        dose: "10 phút",
        is_home: true,
        home_days: "1,3",
    })
    .await?;
    refusal().await?.conflict("home_plan_missing");
    update!(item {
        home_times_per_day: 2_i16
    })
    .await?;
    let approved = refusal().await?.ok();
    assert_eq!(approved["roadmap"]["items"][0]["home_days"], json!([1, 3]));

    Ok(())
}

#[laravel::test]
async fn a_cautious_exercise_goes_home_only_when_the_head_allows_it(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let stairs = technique("Lên cầu thang").await?;
    clinic.group(&[(stairs, FitGroup::Caution)]);
    let draft = case.draft(&[stairs]).await?;
    let mut item = case.item(draft, stairs).await?;
    update!(item {
        safety_note: "Có người đỡ, dừng khi chóng mặt",
        is_home: true,
        home_days: "2",
        home_times_per_day: 1_i16,
    })
    .await?;
    let allow = |allowed| {
        clinic.settings.choices.set(Choices {
            caution_exercises_at_home: allowed,
            ..Choices::default()
        });
    };

    decide(&clinic, &case.doctor, draft, approve())
        .await?
        .conflict("caution_not_allowed_at_home");
    allow(true);
    decide(&clinic, &case.doctor, draft, approve())
        .await?
        .conflict("safety_note_missing");
    update!(item {
        home_support: "Con gái đứng cạnh",
        home_stop_when: "Khi mệt",
    })
    .await?;
    // No choice of the head opens an exercise the patient mustn't do...
    clinic.group(&[(stairs, FitGroup::Locked)]);
    decide(&clinic, &case.doctor, draft, approve())
        .await?
        .conflict("exercise_not_allowed");
    clinic.group(&[(stairs, FitGroup::Caution)]);
    let approved = decide(&clinic, &case.doctor, draft, approve()).await?.ok();
    assert_eq!(approved["roadmap"]["items"][0]["is_home"], true);
    assert_eq!(case.item(draft, stairs).await?.fit_group, Some(ItemGroup::Caution));

    // Taking the permission back hides the exercise at home at once...
    allow(false);
    let url = format!("/api/episodes/{}/roadmap", case.episode);
    let seen = clinic.get(&case.account, &url).await?.ok();
    assert_eq!(seen["roadmap"]["items"][0]["is_home"], false);

    Ok(())
}

#[laravel::test]
async fn a_source_no_longer_in_use_outdates_the_draft(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    clinic.group(&[(sit, FitGroup::Suitable)]);
    let draft = case.draft(&[sit]).await?;
    let (mut document, section) = guideline().await?;
    create!(Citation {
        section_id: section,
        roadmap_item_id: case.item(draft, sit).await?.id,
        quote: "…",
    })
    .await?;
    update!(document {
        suspend_reason: "Sai trang"
    })
    .await?;

    decide(&clinic, &case.doctor, draft, approve())
        .await?
        .conflict("source_inactive");
    let stored = RoadmapVersion::find_or_fail(draft).await?;
    assert_eq!(stored.status, RoadmapVersionStatus::Outdated);
    decide(&clinic, &case.doctor, draft, approve())
        .await?
        .conflict("draft_outdated");

    case.approved(&clinic, &[sit]).await?;
    let mut withdrawn = Technique::find_or_fail(sit).await?;
    update!(withdrawn { is_active: false }).await?;
    let second = case.draft(&[sit]).await?;
    decide(&clinic, &case.doctor, second, approve())
        .await?
        .conflict("source_inactive");

    Ok(())
}

#[laravel::test]
async fn only_the_main_doctor_decides_and_others_never_see_a_draft(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    let running = case.approved(&clinic, &[sit]).await?;
    let draft = case.draft(&[sit]).await?;
    let head = doctor().await?;
    clinic.appoint_head(&head);
    let caregiver = person().await?;
    clinic
        .caregivers
        .granted
        .set(vec![(caregiver.id, case.patient.id, CaregiverGroup::Schedule)]);

    for account in [&head, &case.account, &caregiver, &doctor().await?] {
        decide(&clinic, account, draft, approve()).await?.refused(403);
        clinic
            .get(account, &format!("/api/roadmap-versions/{draft}"))
            .await?
            .refused(403);
    }
    let denied = AccessLog::query()
        .filter(AccessLog::action.eq("ACCESS_DENIED") & AccessLog::result.eq(AccessResult::Denied))
        .filter(AccessLog::patient_id.eq(case.patient.id))
        .count()
        .await?;
    assert_eq!(denied, 8);

    let url = format!("/api/episodes/{}/roadmap-versions", case.episode);
    let for_head = clinic.get(&head, &url).await?.ok();
    assert_eq!(for_head["versions"].as_array().unwrap().len(), 1);
    assert_eq!(for_head["versions"][0]["id"], json!(running));
    assert_eq!(
        clinic.get(&case.doctor, &url).await?.ok()["versions"]
            .as_array()
            .unwrap()
            .len(),
        2
    );
    assert!(
        AccessLog::query()
            .filter(AccessLog::action.eq("ACCESS_GRANTED") & AccessLog::account_id.eq(head.id))
            .exists()
            .await?
    );

    let roadmap = format!("/api/episodes/{}/roadmap", case.episode);
    clinic.get(&caregiver, &roadmap).await?.refused(403);
    clinic
        .caregivers
        .granted
        .set(vec![(caregiver.id, case.patient.id, CaregiverGroup::Roadmap)]);
    clinic.get(&caregiver, &roadmap).await?.ok();

    Ok(())
}

#[laravel::test]
async fn rejecting_needs_a_reason_and_keeps_the_running_version(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    let running = case.approved(&clinic, &[sit]).await?;
    let draft = case.draft(&[sit]).await?;

    decide(&clinic, &case.doctor, draft, json!({ "approved": false }))
        .await?
        .refused(422);
    let body = json!({ "approved": false, "reason": "Chưa hợp mục tiêu" });
    let rejected = decide(&clinic, &case.doctor, draft, body.clone()).await?.ok();

    assert_eq!(rejected["roadmap"]["status"], "rejected");
    assert_eq!(decide(&clinic, &case.doctor, draft, body).await?.ok(), rejected);
    assert_eq!(
        RoadmapVersion::find_or_fail(running).await?.status,
        RoadmapVersionStatus::Approved
    );

    Ok(())
}

#[laravel::test]
async fn a_draft_that_waits_too_long_is_reminded_twice_then_reaches_the_head(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let head = doctor().await?;
    clinic.appoint_head(&head);
    let case = Treated::new(&clinic).await?;
    case.draft(&[technique("Tập ngồi").await?]).await?;
    let therapist = therapist(app::models::TherapyType::Physical).await?;
    let run = async || -> laravel::Result<(usize, usize)> {
        remind().await?;
        remind().await?;
        Ok((clinic.told(&case.doctor).len(), clinic.told(&head).len()))
    };

    app.travel(2.days());
    clinic.set_number("pending_reminder_working_days", 2);
    assert_eq!(run().await?, (0, 0));
    app.travel(1.day());
    assert_eq!(run().await?, (1, 0));
    app.travel(2.days());
    assert_eq!(run().await?, (2, 1));
    app.travel(9.days());
    assert_eq!(run().await?, (2, 1));
    assert_eq!(clinic.told(&therapist), [""; 0]);

    Ok(())
}
