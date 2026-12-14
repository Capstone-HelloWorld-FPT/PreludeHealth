//! From an approved draft to an answer that cites it.

use app::config::filesystems::PRIVATE_DISK;
use app::models::{
    BlockKind, BlockStatus, BoundingBox, Guideline, GuidelineBlock, GuidelineFile, GuidelineRelation,
    GuidelineRevision, PermissionNode, RelationKind, SubjectType, User,
};
use app::services::jwt;
use app::services::permissions::NodePattern;
use laravel::http::client::{self, HttpFake};
use laravel::model::create;
use laravel::prelude::*;
use laravel::storage;
use laravel::str::{self, Uuid};
use laravel::testing::prelude::*;
use serde_json::Value;

async fn token_with(nodes: &[&str]) -> laravel::Result<String> {
    let user = User::factory().create().await?;
    for node in nodes {
        create!(PermissionNode {
            subject_type: SubjectType::User,
            subject_id: user.id,
            node: NodePattern::new(node),
            allowed: true,
        })
        .await?;
    }
    Ok(jwt::issue_tokens(&user).await?.access_token)
}

/// A draft whose blocks all have `status`, one per page.
async fn draft(guideline: &Guideline, status: BlockStatus, pages: &[&str]) -> laravel::Result<i64> {
    let file = match GuidelineFile::query()
        .filter(GuidelineFile::guideline_id.eq(guideline.id))
        .first()
        .await?
    {
        Some(file) => file,
        None => {
            create!(GuidelineFile {
                guideline_id: guideline.id,
                sha256: format!("{:064x}", guideline.id),
                original_name: "qd.pdf",
                size_bytes: 1024,
                page_count: 10,
            })
            .await?
        }
    };
    let number = GuidelineRevision::query()
        .filter(GuidelineRevision::guideline_id.eq(guideline.id))
        .count()
        .await?;
    let revision = create!(GuidelineRevision {
        guideline_id: guideline.id,
        guideline_file_id: file.id,
        number: i32::try_from(number)? + 1,
        import_key: str::uuid(),
        engine: "mineru-standard",
    })
    .await?;
    for (&markdown, page) in pages.iter().zip(1..) {
        create!(GuidelineBlock {
            id: str::uuid(),
            revision_id: revision.id,
            page,
            position: 0,
            kind: BlockKind::Text,
            bbox: BoundingBox([0.1, 0.1, 0.9, 0.2]),
            raw_markdown: markdown,
            markdown,
            status,
            reviewed_at: (status != BlockStatus::Pending).then(laravel::now),
        })
        .await?;
    }
    Ok(revision.id)
}

/// Models that put cerebral palsy on one axis and everything else on another, and answer `answer`.
fn fake_models(answer: &'static str) -> HttpFake {
    client::fake()
        .with("*/embeddings", |request: &client::Request| {
            let body = request.data();
            let data: Vec<Value> = body["input"]
                .as_array()
                .into_iter()
                .flatten()
                .enumerate()
                .map(|(index, text)| {
                    let mut embedding = vec![0.0; 1024];
                    let about_palsy = text.to_string().to_lowercase().contains("bại não");
                    embedding[usize::from(about_palsy)] = 1.0;
                    json!({ "index": index, "embedding": embedding })
                })
                .collect();
            json!({ "data": data })
        })
        .with(
            "*/chat/completions",
            json!({ "choices": [{ "message": { "content": answer } }] }),
        )
}

async fn publish(app: &Application, token: &str, revision: i64) {
    app.post(format!("/api/guideline-revisions/{revision}/approval"))
        .token(token)
        .await
        .assert_no_content();
    app.post(format!("/api/guideline-revisions/{revision}/publication"))
        .token(token)
        .await
        .assert_accepted();
}

async fn ask(app: &Application, token: &str, question: &str) -> Value {
    app.post("/api/guideline-questions")
        .token(token)
        .json(json!({ "question": question }))
        .await
        .assert_ok()
        .json()
        .clone()
}

async fn revisions(app: &Application, token: &str, guideline: &Guideline) -> Value {
    app.get(format!("/api/guidelines/{}", guideline.id))
        .token(token)
        .await
        .assert_ok()
        .json()["revisions"]
        .clone()
}

const PALSY: [&str; 3] = [
    "# BẠI NÃO",
    "## I. ĐẠI CƯƠNG\nTổn thương não không tiến triển.",
    "## II. ĐIỀU TRỊ\nKéo giãn gân gót 30 giây.",
];

#[laravel::test]
async fn a_reviewed_draft_is_approved_published_and_cited(app: Application) -> laravel::Result<()> {
    let _models = fake_models("Kéo giãn gân gót 30 giây [1].");
    let token = token_with(&["guidelines.*"]).await?;
    let palsy = Guideline::factory().create().await?;
    let other = Guideline::factory().create().await?;

    let revision = draft(&palsy, BlockStatus::Approved, &PALSY).await?;
    app.get(format!("/api/guideline-revisions/{revision}/outline"))
        .token(&token)
        .await
        .assert_ok()
        .assert_json_path("sections.2.title", "II. ĐIỀU TRỊ")
        .assert_json_path("chunks.0.heading", "BẠI NÃO")
        .assert_json_path("pending_blocks", 0)
        .assert_json_path("missing_pages", 7);
    publish(&app, &token, revision).await;
    let torticollis = draft(&other, BlockStatus::Approved, &["# VẸO CỔ", "Tập sớm."]).await?;
    publish(&app, &token, torticollis).await;

    assert_eq!(revisions(&app, &token, &palsy).await[0]["status"], "published");

    let reply = ask(&app, &token, "Trẻ bại não điều trị thế nào?").await;
    assert_eq!(reply["status"], "answered");
    assert_eq!(reply["answer"], "Kéo giãn gân gót 30 giây [1].");
    assert_eq!(reply["passages"][0]["heading"], "BẠI NÃO");
    assert_eq!(reply["passages"][0]["first_page"], 2);
    assert_eq!(reply["passages"][0]["document_number"], palsy.document_number);

    Ok(())
}

#[laravel::test]
async fn an_answer_that_cites_nothing_is_withheld(app: Application) -> laravel::Result<()> {
    let _models = fake_models("Theo tôi biết thì nên kéo giãn 60 giây.");
    let token = token_with(&["guidelines.*"]).await?;
    let guideline = Guideline::factory().create().await?;
    let revision = draft(&guideline, BlockStatus::Approved, &PALSY).await?;
    publish(&app, &token, revision).await;

    let reply = ask(&app, &token, "Kéo giãn bao lâu?").await;
    assert_eq!(reply["status"], "not_found");
    assert_eq!(reply["answer"], Value::Null);
    assert_eq!(reply["passages"].as_array().map(Vec::len), Some(1));

    Ok(())
}

#[laravel::test]
async fn only_a_finished_review_can_be_approved_and_reopening_undoes_it(app: Application) -> laravel::Result<()> {
    let token = token_with(&["guidelines.*"]).await?;
    let guideline = Guideline::factory().create().await?;
    let approval = |revision: i64| format!("/api/guideline-revisions/{revision}/approval");

    let pending = draft(&guideline, BlockStatus::Pending, &PALSY).await?;
    app.post(approval(pending)).token(&token).await.assert_conflict();

    // Without a level 1 heading there is no disease or technique to find.
    let untitled = Guideline::factory().create().await?;
    let untitled = draft(&untitled, BlockStatus::Approved, &["## I. ĐẠI CƯƠNG", "Nội dung."]).await?;
    app.post(approval(untitled)).token(&token).await.assert_conflict();

    let reviewed = Guideline::factory().create().await?;
    let revision = draft(&reviewed, BlockStatus::Approved, &PALSY).await?;
    let block = GuidelineBlock::query()
        .filter(GuidelineBlock::revision_id.eq(revision))
        .first()
        .await?
        .or_abort(404)?;
    let edit = async |id: Uuid| {
        app.patch(format!("/api/guideline-blocks/{id}"))
            .token(&token)
            .json(json!({ "lock_version": 1, "markdown": "# BẠI NÃO TRẺ EM" }))
            .await
    };
    app.post(approval(revision)).token(&token).await.assert_no_content();
    edit(block.id).await.assert_conflict();
    app.delete(approval(revision)).token(&token).await.assert_no_content();
    edit(block.id).await.assert_ok();

    Ok(())
}

#[laravel::test]
async fn a_new_revision_takes_over_and_the_old_one_can_come_back(app: Application) -> laravel::Result<()> {
    let _models = fake_models("KHONG_TIM_THAY");
    let token = token_with(&["guidelines.*"]).await?;
    let guideline = Guideline::factory().create().await?;

    let first = draft(&guideline, BlockStatus::Approved, &PALSY).await?;
    publish(&app, &token, first).await;
    let second = draft(&guideline, BlockStatus::Approved, &["# BẠI NÃO", "Bản sửa."]).await?;
    publish(&app, &token, second).await;

    let statuses = |revisions: &Value| [revisions[0]["status"].clone(), revisions[1]["status"].clone()];
    assert_eq!(
        statuses(&revisions(&app, &token, &guideline).await),
        ["published", "archived"]
    );
    let reply = ask(&app, &token, "Bại não").await;
    assert_eq!(reply["passages"].as_array().map(Vec::len), Some(1));
    assert_eq!(reply["passages"][0]["content"], "Bản sửa.");

    app.post(format!("/api/guideline-revisions/{first}/publication"))
        .token(&token)
        .await
        .assert_accepted();
    assert_eq!(
        statuses(&revisions(&app, &token, &guideline).await),
        ["archived", "published"]
    );

    app.delete(format!("/api/guideline-revisions/{first}/publication"))
        .token(&token)
        .await
        .assert_no_content();
    assert_eq!(ask(&app, &token, "Bại não").await["passages"], json!([]));

    Ok(())
}

#[laravel::test]
async fn replaced_guidelines_are_never_quoted(app: Application) -> laravel::Result<()> {
    let _models = fake_models("KHONG_TIM_THAY");
    let token = token_with(&["guidelines.*"]).await?;
    let old = Guideline::factory().create().await?;
    let revision = draft(&old, BlockStatus::Approved, &PALSY).await?;
    publish(&app, &token, revision).await;
    assert_ne!(ask(&app, &token, "Bại não").await["passages"], json!([]));

    let new = Guideline::factory().create().await?;
    create!(GuidelineRelation {
        guideline_id: new.id,
        target_id: old.id,
        kind: RelationKind::Replaces,
    })
    .await?;
    assert_eq!(ask(&app, &token, "Bại não").await["passages"], json!([]));

    Ok(())
}

#[laravel::test]
async fn publishing_and_asking_need_their_permissions(app: Application) -> laravel::Result<()> {
    let reviewer = token_with(&["guidelines.view", "guidelines.review"]).await?;
    let guideline = Guideline::factory().create().await?;
    let revision = draft(&guideline, BlockStatus::Approved, &PALSY).await?;
    app.post(format!("/api/guideline-revisions/{revision}/approval"))
        .token(&reviewer)
        .await
        .assert_no_content();

    let publication = format!("/api/guideline-revisions/{revision}/publication");
    app.post(&publication).token(&reviewer).await.assert_forbidden();
    app.delete(&publication).token(&reviewer).await.assert_forbidden();
    app.post("/api/guideline-questions")
        .token(&reviewer)
        .json(json!({ "question": "Bại não" }))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn a_guideline_is_edited_and_deleted_only_while_unused(app: Application) -> laravel::Result<()> {
    storage::fake(PRIVATE_DISK)?;
    let token = token_with(&["guidelines.*"]).await?;
    let mistyped = Guideline::factory().create().await?;
    let used = Guideline::factory().create().await?;
    draft(&used, BlockStatus::Pending, &PALSY).await?;
    let path = format!("/api/guidelines/{}", mistyped.id);
    let save = |replaces: Vec<i64>| {
        json!({
            "document_number": "3109/QĐ-BYT",
            "title": "Hướng dẫn chẩn đoán, điều trị",
            "kind": "treatment",
            "issued_on": "2014-08-19",
            "effective_on": null,
            "replaces": replaces,
        })
    };

    app.put(&path)
        .token(&token)
        .json(save(vec![mistyped.id]))
        .await
        .assert_unprocessable();
    app.put(&path).token(&token).json(save(vec![used.id])).await.assert_ok();
    app.get(&path)
        .token(&token)
        .await
        .assert_json_path("guideline.document_number", "3109/QĐ-BYT")
        .assert_json_path("guideline.replaces.0", used.id);

    app.delete(format!("/api/guidelines/{}", used.id))
        .token(&token)
        .await
        .assert_conflict();
    app.delete(&path).token(&token).await.assert_no_content();
    app.get(&path).token(&token).await.assert_not_found();

    Ok(())
}
