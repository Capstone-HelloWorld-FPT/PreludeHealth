use app::models::{
    Citation, ClinicalFinding, ClinicalRecord, ClinicalStage, ClinicalStageStatus, Condition, OrderKind, OrderStatus,
    Proposal, RoadmapItem, RoadmapVersion, RoadmapVersionStatus, TherapyOrder, TherapyType,
};
use app::port::exercise_fit::FitGroup;
use app::services::proposals::reminders::remind;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{Uuid, uuid7};
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, doctor, guideline, technique, therapist};

fn stage(target: &str) -> Value {
    json!({
        "client_key": uuid7(),
        "kind": "clinical_stage",
        "target_stage": target,
        "reason": "Người bệnh đã tự đứng",
    })
}

fn roadmap(changes: &Value) -> Value {
    json!({
        "client_key": uuid7(),
        "kind": "roadmap_change",
        "changes": changes,
        "reason": "Bài hiện tại quá nhẹ",
    })
}

/// Sends a proposal to drop one of two exercises, from a new therapist of the patient.
pub async fn send_roadmap_change(clinic: &Clinic, case: &Treated) -> laravel::Result<Uuid> {
    let (sit, stand) = (technique("Tập ngồi").await?, technique("Tập đứng").await?);
    case.approved(clinic, &[sit, stand]).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    let sent = clinic
        .post(
            &physiotherapist,
            &format!("/api/episodes/{}/proposals", case.episode),
            roadmap(&json!([{ "action": "remove", "technique_id": sit }])),
        )
        .await?
        .ok();

    Ok(sent["proposal"]["id"].as_str().unwrap().parse()?)
}

async fn score(case: &Treated) -> laravel::Result<Uuid> {
    let order = create!(TherapyOrder {
        episode_id: case.episode,
        doctor_id: case.doctor.id,
        kind: OrderKind::Assessment,
        skill: TherapyType::Physical,
        status: OrderStatus::Completed,
    })
    .await?;
    let score = create!(Condition {
        episode_id: case.episode,
        order_id: order.id,
        barthel: 60_i16,
        created_by: case.doctor.id,
    })
    .await?;

    Ok(score.id)
}

#[laravel::test]
async fn a_stage_proposal_needs_a_recent_ordered_score(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    let url = format!("/api/episodes/{}/proposals", case.episode);

    clinic
        .post(&physiotherapist, &url, stage("integration"))
        .await?
        .refused(403);
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    clinic
        .post(&physiotherapist, &url, stage("integration"))
        .await?
        .conflict("setting_missing");
    clinic.set_number("evidence_max_days", 14);
    clinic
        .post(&physiotherapist, &url, stage("integration"))
        .await?
        .conflict("evidence_too_old");
    let evidence = score(&case).await?;
    clinic
        .post(&physiotherapist, &url, stage("spastic"))
        .await?
        .refused(422);
    app.travel(15.days());
    clinic
        .post(&physiotherapist, &url, stage("integration"))
        .await?
        .conflict("evidence_too_old");
    app.travel_back();

    let sent = clinic.post(&physiotherapist, &url, stage("integration")).await?.ok();
    assert_eq!(sent["proposal"]["evidence_assessment_id"], evidence.to_string());
    clinic
        .post(&physiotherapist, &url, stage("flaccid"))
        .await?
        .conflict("proposal_pending");
    assert_eq!(clinic.told(&case.doctor).last(), Some(&"proposal.sent"));

    Ok(())
}

#[laravel::test]
async fn accepting_a_stage_makes_a_new_examination_and_asks_to_review_the_roadmap(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    clinic.set_number("evidence_max_days", 14);
    let case = Treated::new(&clinic).await?;
    let running = case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    score(&case).await?;
    let before = ClinicalRecord::query()
        .filter(ClinicalRecord::episode_id.eq(case.episode))
        .first_or_fail()
        .await?;
    create!(ClinicalFinding {
        clinical_record_id: before.id,
        factor_code: "co_cung",
        value: "yes",
        examined_on: "2026-11-02".parse::<laravel::time::civil::Date>()?,
    })
    .await?;
    let url = format!("/api/episodes/{}/proposals", case.episode);
    let sent = clinic.post(&physiotherapist, &url, stage("integration")).await?.ok();
    let url = format!("/api/proposals/{}/decision", sent["proposal"]["id"].as_str().unwrap());

    let head = doctor().await?;
    clinic.appoint_head(&head);
    for account in [&physiotherapist, &head] {
        clinic
            .put(account, &url, json!({ "accepted": true }))
            .await?
            .refused(403);
    }
    // Another stage than the proposed one needs a reason...
    clinic
        .put(
            &case.doctor,
            &url,
            json!({ "accepted": true, "target_stage": "flaccid" }),
        )
        .await?
        .refused(422);
    let first = clinic.put(&case.doctor, &url, json!({ "accepted": true })).await?.ok();
    let again = clinic.put(&case.doctor, &url, json!({ "accepted": true })).await?.ok();

    assert_eq!(first, again);
    let id: Uuid = first["examination_id"].as_str().unwrap().parse()?;
    let after = ClinicalRecord::find_or_fail(id).await?;
    assert_eq!(
        (after.version_no, after.diagnosis),
        (before.version_no + 1, before.diagnosis)
    );
    let finding = ClinicalFinding::query()
        .filter(ClinicalFinding::clinical_record_id.eq(id))
        .first_or_fail()
        .await?;
    assert_eq!(finding.examined_on.to_string(), "2026-11-02");
    let condition = Condition::query()
        .filter(Condition::clinical_record_id.eq(id))
        .first_or_fail()
        .await?;
    assert_eq!(condition.clinical_stage, Some(ClinicalStage::Integration));
    assert_eq!(condition.clinical_stage_status, Some(ClinicalStageStatus::Confirmed));
    assert!(RoadmapVersion::find_or_fail(running).await?.needs_review_at.is_some());
    for kind in ["examination.stage_changed", "proposal.decided"] {
        assert!(clinic.told(&physiotherapist).contains(&kind));
    }

    Ok(())
}

#[laravel::test]
async fn accepting_a_roadmap_change_only_makes_a_draft(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let (sit, stand, walk, jump) = (
        technique("Tập ngồi").await?,
        technique("Tập đứng").await?,
        technique("Tập đi").await?,
        technique("Tập nhảy").await?,
    );
    let running = case.approved(&clinic, &[sit, stand]).await?;
    clinic.group(&[
        (sit, FitGroup::Suitable),
        (stand, FitGroup::Suitable),
        (jump, FitGroup::NotYet),
    ]);
    let physiotherapist = therapist(TherapyType::Physical).await?;
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    let url = format!("/api/episodes/{}/proposals", case.episode);

    let add = |id: Uuid| json!([{ "action": "add", "technique_id": id }]);
    clinic
        .post(&physiotherapist, &url, roadmap(&add(jump)))
        .await?
        .conflict("exercise_not_allowed");
    clinic
        .post(&physiotherapist, &url, roadmap(&add(sit)))
        .await?
        .refused(422);
    clinic
        .post(&physiotherapist, &url, roadmap(&json!([])))
        .await?
        .refused(422);
    let changes = json!([
        { "action": "remove", "technique_id": sit, "note": null },
        { "action": "reduce_dose", "technique_id": stand, "note": "Còn 5 phút" },
        { "action": "add", "technique_id": walk },
    ]);
    let sent = clinic.post(&physiotherapist, &url, roadmap(&changes)).await?.ok();
    assert_eq!(sent["proposal"]["changes"][1]["note"], "Còn 5 phút");
    let url = format!("/api/proposals/{}/decision", sent["proposal"]["id"].as_str().unwrap());
    let decided = clinic
        .put(
            &case.doctor,
            &url,
            json!({ "accepted": true, "accepted_technique_ids": [stand, walk] }),
        )
        .await?
        .ok();

    let draft = RoadmapVersion::find_or_fail(decided["draft_id"].as_str().unwrap().parse::<Uuid>()?).await?;
    assert_eq!(draft.status, RoadmapVersionStatus::Draft);
    assert_eq!(draft.based_on_version_id, Some(running));
    let items = RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(draft.id))
        .order_by(RoadmapItem::sort_order.asc())
        .get()
        .await?;
    let seen: Vec<_> = items.iter().map(|it| (it.technique_id, it.dose.is_some())).collect();
    // The doctor writes the dose of the new exercise before approving...
    assert_eq!(seen, [(Some(sit), true), (Some(stand), true), (Some(walk), false)]);
    assert_eq!(
        RoadmapVersion::find_or_fail(running).await?.status,
        RoadmapVersionStatus::Approved
    );

    Ok(())
}

#[laravel::test]
async fn a_rejection_needs_a_reason_and_a_proposal_for_an_old_version_says_so(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let id = send_roadmap_change(&clinic, &case).await?;
    let url = format!("/api/proposals/{id}/decision");

    clinic
        .put(&case.doctor, &url, json!({ "accepted": false }))
        .await?
        .refused(422);
    case.approved(&clinic, &[technique("Tập đi").await?]).await?;
    let body = json!({ "accepted": false, "reason": "Chưa cần đổi" });
    let rejected = clinic.put(&case.doctor, &url, body).await?.ok();
    assert_eq!(rejected["proposal"]["status"], "rejected");
    assert_eq!(rejected["proposal"]["is_for_earlier_version"], true);
    clinic
        .put(&case.doctor, &url, json!({ "accepted": true }))
        .await?
        .conflict("wrong_state");

    Ok(())
}

#[laravel::test]
async fn waiting_proposals_remind_the_doctor_then_the_head(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    clinic.set_number("pending_reminder_working_days", 2);
    let case = Treated::new(&clinic).await?;
    let head = doctor().await?;
    clinic.appoint_head(&head);
    let id = send_roadmap_change(&clinic, &case).await?;
    let reminded = |who| {
        clinic
            .told(who)
            .iter()
            .filter(|kind| **kind == "proposal.waiting")
            .count()
    };

    remind().await?;
    assert_eq!(reminded(&case.doctor), 0);
    let mut proposal = Proposal::find_or_fail(id).await?;
    let long_ago = laravel::now().timestamp().minus((24 * 21).hours());
    update!(proposal { created_at: long_ago }).await?;
    remind().await?;
    remind().await?;
    assert_eq!((reminded(&case.doctor), reminded(&head)), (1, 1));

    Ok(())
}

#[laravel::test]
async fn the_main_doctor_confirms_the_stage_a_covering_doctor_entered(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let running = case.approved(&clinic, &[technique("Tập ngồi").await?]).await?;
    let covering = doctor().await?;
    let examined = async |stage: ClinicalStage| -> laravel::Result<Uuid> {
        let earlier = ClinicalRecord::query()
            .filter(ClinicalRecord::episode_id.eq(case.episode))
            .count()
            .await?;
        let record = create!(ClinicalRecord {
            episode_id: case.episode,
            version_no: i32::try_from(earlier)? + 1,
            diagnosis: "Nhồi máu não",
            is_stroke: true,
            is_outpatient_fit: true,
            created_by: covering.id,
        })
        .await?;
        create!(Condition {
            episode_id: case.episode,
            clinical_record_id: record.id,
            clinical_stage: stage,
            clinical_stage_status: ClinicalStageStatus::Proposed,
            created_by: covering.id,
        })
        .await?;

        Ok(record.id)
    };
    let url = |id: Uuid| format!("/api/examinations/{id}/clinical-stage");

    let first = examined(ClinicalStage::Integration).await?;
    clinic
        .put(&covering, &url(first), json!({ "confirmed": true }))
        .await?
        .refused(403);
    clinic
        .put(&case.doctor, &url(first), json!({ "confirmed": false }))
        .await?
        .refused(422);
    let confirmed = clinic
        .put(&case.doctor, &url(first), json!({ "confirmed": true }))
        .await?
        .ok();
    assert_eq!(confirmed["examination"]["clinical_stage_status"], "confirmed");
    assert!(RoadmapVersion::find_or_fail(running).await?.needs_review_at.is_some());
    assert_eq!(clinic.told(&covering), ["examination.stage_decided"]);

    let second = examined(ClinicalStage::Flaccid).await?;
    let body = json!({ "confirmed": false, "reason": "Cơ lực vẫn tốt" });
    let rejected = clinic.put(&case.doctor, &url(second), body).await?.ok();
    assert_eq!(rejected["examination"]["clinical_stage_status"], "rejected");
    // An examination that isn't the latest any more can't be decided...
    clinic
        .put(&case.doctor, &url(first), json!({ "confirmed": true }))
        .await?
        .conflict("wrong_state");

    Ok(())
}

#[laravel::test]
async fn the_draft_of_an_accepted_change_keeps_the_sources(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let proposal = send_roadmap_change(&clinic, &case).await?;
    let kept = RoadmapItem::query()
        .filter(RoadmapItem::title.eq("Tập đứng"))
        .first_or_fail()
        .await?;
    let (mut document, section) = guideline().await?;
    create!(Citation {
        section_id: section,
        roadmap_item_id: kept.id,
        quote: "…",
    })
    .await?;

    let decided = clinic
        .put(
            &case.doctor,
            &format!("/api/proposals/{proposal}/decision"),
            json!({ "accepted": true }),
        )
        .await?
        .ok();
    update!(document {
        suspend_reason: "Sai trang"
    })
    .await?;
    let draft = decided["draft_id"].as_str().unwrap();
    clinic
        .put(
            &case.doctor,
            &format!("/api/roadmap-versions/{draft}/decision"),
            json!({ "approved": true }),
        )
        .await?
        .conflict("source_inactive");

    Ok(())
}
