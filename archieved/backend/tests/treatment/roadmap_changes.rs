use app::models::{AccessLog, Condition, ExerciseLock, RoadmapVersion, RoadmapVersionStatus, TherapyType};
use app::port::exercise_fit::FitGroup;
use app::port::roadmaps::Roadmaps;
use app::port::settings::Choices;
use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::support::{Clinic, Treated, technique, therapist};

/// What storing an examination does.
async fn recheck(app: &Application, case: &Treated) -> laravel::Result<()> {
    let roadmaps = app.resolve::<dyn Roadmaps>().await;

    db::transaction(async |_| roadmaps.recheck(case.episode).await).await
}

#[laravel::test]
async fn an_exercise_that_became_unfit_is_locked_at_once_and_stays_locked_without_the_new_draft(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let physiotherapist = therapist(TherapyType::Physical).await?;
    case.assign(&physiotherapist, TherapyType::Physical).await?;
    let (sit, stand, walk) = (
        technique("Tập ngồi").await?,
        technique("Tập đứng").await?,
        technique("Tập đi").await?,
    );
    let running = case.approved(&clinic, &[sit, stand, walk]).await?;
    let old_draft = case.draft(&[sit]).await?;

    case.examine(false).await?;
    clinic.group(&[
        (sit, FitGroup::Suitable),
        (stand, FitGroup::Locked),
        (walk, FitGroup::NotYet),
    ]);
    recheck(&app, &case).await?;
    recheck(&app, &case).await?;

    assert_eq!(ExerciseLock::query().count().await?, 2);
    let locked = AccessLog::query()
        .filter(AccessLog::action.eq("EXERCISE_LOCKED"))
        .count()
        .await?;
    assert_eq!(locked, 2);
    for account in [&case.doctor, &physiotherapist, &case.account] {
        assert!(clinic.told(account).contains(&"roadmap.exercise_locked"));
    }
    let old_draft = RoadmapVersion::find_or_fail(old_draft).await?;
    assert_eq!(old_draft.status, RoadmapVersionStatus::Outdated);

    let new_draft = case.draft(&[sit]).await?;
    clinic
        .put(
            &case.doctor,
            &format!("/api/roadmap-versions/{new_draft}/decision"),
            json!({ "approved": false, "reason": "Giữ bản cũ" }),
        )
        .await?
        .ok();
    // The same rules calling it suitable again isn't enough: a doctor has to approve a new version...
    clinic.group(&[
        (sit, FitGroup::Suitable),
        (stand, FitGroup::Suitable),
        (walk, FitGroup::Suitable),
    ]);
    recheck(&app, &case).await?;
    let url = format!("/api/episodes/{}/roadmap", case.episode);
    let seen = clinic.get(&case.account, &url).await?.ok();
    let locks: Vec<&Value> = seen["roadmap"]["items"]
        .as_array()
        .unwrap()
        .iter()
        .map(|item| &item["is_locked"])
        .collect();
    assert_eq!(locks, [false, true, true]);
    assert!(seen["roadmap"]["needs_review_at"].is_string());
    let exercises = app
        .resolve::<dyn Roadmaps>()
        .await
        .approved(case.episode)
        .await?
        .unwrap()
        .exercises;
    assert_eq!(exercises.iter().filter(|it| it.is_locked).count(), 2);

    let kept = clinic
        .put(
            &case.doctor,
            &format!("/api/roadmap-versions/{running}/review"),
            json!({ "reason": "Hai bài đã khóa, các bài khác vẫn hợp" }),
        )
        .await?
        .ok();
    assert_eq!(kept["roadmap"]["needs_review_at"], Value::Null);

    Ok(())
}

#[laravel::test]
async fn an_exercise_that_now_needs_caution_stops_at_home_even_when_the_head_allows_it(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    clinic.group(&[(sit, FitGroup::Suitable)]);
    let draft = case.draft(&[sit]).await?;
    let mut item = case.item(draft, sit).await?;
    update!(item {
        is_home: true,
        home_days: "1",
        home_times_per_day: 1_i16,
    })
    .await?;
    case.approve(&clinic, draft).await?;
    clinic.settings.choices.set(Choices {
        caution_exercises_at_home: true,
        ..Choices::default()
    });

    clinic.group(&[(sit, FitGroup::Caution)]);
    recheck(&app, &case).await?;

    let roadmap = app
        .resolve::<dyn Roadmaps>()
        .await
        .approved(case.episode)
        .await?
        .unwrap();
    assert!(!roadmap.exercises[0].is_home);
    assert!(!roadmap.exercises[0].is_locked);

    Ok(())
}

#[laravel::test]
async fn a_suspected_new_stroke_pauses_everything_until_the_main_doctor_examined_again(
    app: Application,
) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    let running = case.approved(&clinic, &[sit]).await?;
    let url = format!("/api/roadmap-versions/{running}/pause");

    case.examine(true).await?;
    db::query!("ALTER TABLE access_logs ADD CONSTRAINT log_is_down CHECK (false) NOT VALID")
        .statement()
        .await?;
    // The emergency doesn't wait for the log...
    recheck(&app, &case).await?;
    db::query!("ALTER TABLE access_logs DROP CONSTRAINT log_is_down")
        .statement()
        .await?;

    let roadmap = app
        .resolve::<dyn Roadmaps>()
        .await
        .approved(case.episode)
        .await?
        .unwrap();
    assert!(roadmap.is_paused);
    assert!(clinic.told(&case.account).contains(&"roadmap.paused"));
    clinic
        .delete(&case.doctor, &url)
        .await?
        .conflict("new_stroke_suspected");
    let draft = case.draft(&[sit]).await?;
    clinic
        .put(
            &case.doctor,
            &format!("/api/roadmap-versions/{draft}/decision"),
            json!({ "approved": true }),
        )
        .await?
        .conflict("new_stroke_suspected");

    case.examine(false).await?;
    let resumed = clinic.delete(&case.doctor, &url).await?.ok();
    assert_eq!(resumed["roadmap"]["paused_at"], Value::Null);
    assert_eq!(clinic.delete(&case.doctor, &url).await?.ok(), resumed);

    Ok(())
}

#[laravel::test]
async fn a_worse_score_only_suggests_and_the_doctor_pauses_with_a_reason(app: Application) -> laravel::Result<()> {
    let clinic = Clinic::open(&app);
    let case = Treated::new(&clinic).await?;
    let sit = technique("Tập ngồi").await?;
    let running = case.approved(&clinic, &[sit]).await?;
    for barthel in [60_i16, 40] {
        create!(Condition {
            episode_id: case.episode,
            barthel: barthel,
            created_by: case.doctor.id,
            recorded_at: laravel::now(),
        })
        .await?;
        app.travel(1.minute());
    }

    // Without the clinic's number there's nothing to compare with...
    recheck(&app, &case).await?;
    assert!(!clinic.told(&case.doctor).contains(&"roadmap.review_needed"));
    clinic
        .settings
        .numbers
        .set([("barthel_worsening_points".to_owned(), 10)].into());
    recheck(&app, &case).await?;
    assert!(clinic.told(&case.doctor).contains(&"roadmap.review_needed"));
    let roadmaps = app.resolve::<dyn Roadmaps>().await;
    assert!(!roadmaps.approved(case.episode).await?.unwrap().is_paused);

    let url = format!("/api/roadmap-versions/{running}/pause");
    clinic
        .put(&case.doctor, &url, json!({ "reason": "" }))
        .await?
        .refused(422);
    let body = json!({ "reason": "Điểm giảm" });
    clinic.put(&case.account, &url, body.clone()).await?.refused(403);
    let paused = clinic.put(&case.doctor, &url, body.clone()).await?.ok();
    assert_eq!(paused["roadmap"]["pause_reason"], "Điểm giảm");
    assert_eq!(clinic.put(&case.doctor, &url, body).await?.ok(), paused);
    assert!(roadmaps.approved(case.episode).await?.unwrap().is_paused);

    Ok(())
}
