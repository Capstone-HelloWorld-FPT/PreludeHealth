use app::config::filesystems::PRIVATE_DISK;
use app::models::{Account, Guideline, GuidelineBlock, GuidelineBlockEdit, PermissionNode, SubjectType};
use app::services::jwt;
use app::services::permissions::NodePattern;
use laravel::http::client::Attachment;
use laravel::model::create;
use laravel::prelude::*;
use laravel::storage;
use laravel::str::Uuid;
use laravel::testing::TestResponse;
use laravel::testing::prelude::*;
use serde_json::Value;

const FIRST_KEY: &str = "0193b5a0-0000-7000-8000-000000000001";
const SECOND_KEY: &str = "0193b5a0-0000-7000-8000-000000000002";
const FIRST_BLOCK: &str = "0193b5a0-0000-7000-8000-0000000000b1";
const SECOND_BLOCK: &str = "0193b5a0-0000-7000-8000-0000000000b2";

async fn token_with(nodes: &[&str]) -> laravel::Result<String> {
    let account = Account::factory().create().await?;
    for node in nodes {
        create!(PermissionNode {
            subject_type: SubjectType::Account,
            subject_id: account.id,
            node: NodePattern::new(node),
            allowed: true,
        })
        .await?;
    }
    Ok(jwt::issue_tokens(&account, None).await?.access_token)
}

async fn start(app: &Application, token: &str, guideline: &Guideline, key: &str, pdf: &str) -> TestResponse {
    app.post(format!("/api/guidelines/{}/revisions", guideline.id))
        .token(token)
        .header("accept", "application/json")
        .form([("import_key", key), ("engine", "mineru-standard"), ("page_count", "3")])
        .attach("file", Attachment::from_data(format!("%PDF-1.4\n{pdf}"), "qd.pdf"))
        .await
}

fn block(id: &str, page: i32, markdown: &str) -> Value {
    json!({
        "id": id,
        "page": page,
        "position": 0,
        "kind": "text",
        "bbox": [0.1, 0.1, 0.9, 0.2],
        "raw_markdown": markdown,
        "markdown": markdown,
        "status": "pending",
    })
}

async fn send(app: &Application, token: &str, revision: &Value, blocks: &[Value]) -> TestResponse {
    app.post(format!("/api/guideline-revisions/{revision}/blocks"))
        .token(token)
        .json(json!({ "blocks": blocks }))
        .await
}

/// A draft holding one block, and the draft's id.
async fn draft_with_block(app: &Application, token: &str) -> laravel::Result<Value> {
    let guideline = Guideline::factory().create().await?;
    let started = start(app, token, &guideline, FIRST_KEY, "one").await;
    let revision = started.assert_created().json()["revision"]["id"].clone();
    send(app, token, &revision, &[block(FIRST_BLOCK, 1, "Kéo giãn gân gót")])
        .await
        .assert_no_content();
    Ok(revision)
}

#[laravel::test]
async fn a_lost_connection_can_be_retried_without_duplicates(app: Application) -> laravel::Result<()> {
    storage::fake(PRIVATE_DISK)?;
    let token = token_with(&["guidelines.*"]).await?;
    let guideline = Guideline::factory().create().await?;

    let first = start(&app, &token, &guideline, FIRST_KEY, "one").await;
    let again = start(&app, &token, &guideline, FIRST_KEY, "one").await;
    let revision = first.assert_created().json()["revision"]["id"].clone();
    assert_eq!(again.assert_created().json()["revision"]["id"], revision);

    let first_page = [block(FIRST_BLOCK, 1, "Đại cương")];
    send(&app, &token, &revision, &first_page).await.assert_no_content();
    send(&app, &token, &revision, &first_page).await.assert_no_content();
    // Pages extracted later join the same draft.
    send(&app, &token, &revision, &[block(SECOND_BLOCK, 2, "Chỉ định")])
        .await
        .assert_no_content();

    let shown = app
        .get(format!("/api/guideline-revisions/{revision}"))
        .token(&token)
        .await;
    let blocks = shown.assert_ok().json()["blocks"].clone();
    assert_eq!(blocks.as_array().map(Vec::len), Some(2));

    let file = shown.json()["file"]["id"].clone();
    app.get(format!("/api/guideline-files/{file}"))
        .token(&token)
        .await
        .assert_ok()
        .assert_see("%PDF-1.4\none");

    app.get("/api/guidelines")
        .token(&token)
        .await
        .assert_json_path("guidelines.0.draft.blocks", 2)
        .assert_json_path("guidelines.0.draft.approved", 0);

    Ok(())
}

#[laravel::test]
async fn two_admins_share_one_draft_instead_of_making_two(app: Application) -> laravel::Result<()> {
    storage::fake(PRIVATE_DISK)?;
    let token = token_with(&["guidelines.*"]).await?;
    let other = token_with(&["guidelines.*"]).await?;
    let guideline = Guideline::factory().create().await?;
    let another = Guideline::factory().create().await?;

    let started = start(&app, &token, &guideline, FIRST_KEY, "one").await;
    let revision = started.assert_created().json()["revision"]["id"].clone();
    start(&app, &other, &guideline, SECOND_KEY, "one")
        .await
        .assert_conflict();
    // The same PDF under another decree is a mistake, not a second import.
    start(&app, &other, &another, SECOND_KEY, "one")
        .await
        .assert_unprocessable();

    send(&app, &token, &revision, &[block(FIRST_BLOCK, 1, "Đại cương")])
        .await
        .assert_no_content();
    send(&app, &other, &revision, &[block(SECOND_BLOCK, 1, "Đại cương")])
        .await
        .assert_conflict();
    send(&app, &other, &revision, &[block(SECOND_BLOCK, 4, "Ngoài tài liệu")])
        .await
        .assert_unprocessable();

    // Discarding makes room for a new import, even of the same PDF.
    app.delete(format!("/api/guideline-revisions/{revision}"))
        .token(&other)
        .await
        .assert_no_content();
    start(&app, &other, &guideline, SECOND_KEY, "one")
        .await
        .assert_created()
        .assert_json_path("revision.number", 2);
    send(&app, &token, &revision, &[block(SECOND_BLOCK, 2, "Chỉ định")])
        .await
        .assert_conflict();

    Ok(())
}

#[laravel::test]
async fn a_picture_without_words_is_kept(app: Application) -> laravel::Result<()> {
    storage::fake(PRIVATE_DISK)?;
    let token = token_with(&["guidelines.import"]).await?;
    let revision = draft_with_block(&app, &token).await?;

    let id = "0199b0a0-0000-7000-8000-0000000000aa";
    let mut picture = block(id, 2, "");
    picture["kind"] = json!("image");
    send(&app, &token, &revision, &[picture]).await.assert_no_content();
    let picture = GuidelineBlock::find(id.parse::<Uuid>()?).await?.or_abort(404)?;
    assert_eq!(picture.markdown, "");

    Ok(())
}

#[laravel::test]
async fn a_change_based_on_an_old_version_is_refused(app: Application) -> laravel::Result<()> {
    storage::fake(PRIVATE_DISK)?;
    let token = token_with(&["guidelines.*"]).await?;
    let other = token_with(&["guidelines.*"]).await?;
    draft_with_block(&app, &token).await?;
    let path = format!("/api/guideline-blocks/{FIRST_BLOCK}");

    app.patch(&path)
        .token(&token)
        .json(json!({ "lock_version": 1, "status": "approved" }))
        .await
        .assert_ok()
        .assert_json_path("block.status", "approved")
        .assert_json_path("block.lock_version", 2);

    app.patch(&path)
        .token(&other)
        .json(json!({ "lock_version": 1, "markdown": "Ghi đè" }))
        .await
        .assert_conflict()
        .assert_json_path("block.markdown", "Kéo giãn gân gót")
        .assert_json_path("block.lock_version", 2);

    // Corrected text has not been approved yet, whoever approved the old one.
    app.patch(&path)
        .token(&other)
        .json(json!({ "lock_version": 2, "markdown": "Kéo giãn gân gót 2 lần/ngày" }))
        .await
        .assert_ok()
        .assert_json_path("block.status", "pending")
        .assert_json_path("block.reviewed_by", Value::Null);

    // The person who wrote it may approve it.
    app.patch(&path)
        .token(&other)
        .json(json!({ "lock_version": 3, "status": "approved" }))
        .await
        .assert_ok();

    let id: Uuid = FIRST_BLOCK.parse()?;
    let edits = GuidelineBlockEdit::query()
        .filter(GuidelineBlockEdit::block_id.eq(id))
        .count()
        .await?;
    assert_eq!(edits, 3);
    let block = GuidelineBlock::find(id).await?.or_abort(404)?;
    assert_eq!(block.raw_markdown, "Kéo giãn gân gót");

    Ok(())
}

#[laravel::test]
async fn each_step_needs_its_permission(app: Application) -> laravel::Result<()> {
    storage::fake(PRIVATE_DISK)?;
    let importer = token_with(&["guidelines.import"]).await?;
    let viewer = token_with(&["guidelines.view"]).await?;
    let editor = token_with(&["guidelines.edit"]).await?;
    let revision = draft_with_block(&app, &importer).await?;
    let path = format!("/api/guideline-blocks/{FIRST_BLOCK}");

    let mut approved = block(SECOND_BLOCK, 2, "Chỉ định");
    approved["status"] = json!("approved");
    send(&app, &importer, &revision, &[approved]).await.assert_forbidden();

    for (token, change) in [
        (&viewer, json!({ "lock_version": 1, "markdown": "Sửa" })),
        (&viewer, json!({ "lock_version": 1, "status": "approved" })),
    ] {
        app.patch(&path).token(token).json(change).await.assert_forbidden();
    }
    // Studio editors (`guidelines.edit`) can both edit and mark blocks ready, plus claim page ranges.
    app.patch(&path)
        .token(&editor)
        .json(json!({ "lock_version": 1, "status": "approved", "stitch_mode": "merge" }))
        .await
        .assert_ok()
        .assert_json_path("block.status", "approved")
        .assert_json_path("block.continues_previous", true);
    app.post(format!("/api/guideline-revisions/{revision}/claims"))
        .token(&editor)
        .json(json!({ "first_page": 1, "last_page": 2 }))
        .await
        .assert_ok()
        .assert_json_path("claims.0.first_page", 1)
        .assert_json_path("claims.0.last_page", 2);
    app.get(format!("/api/guideline-revisions/{revision}/blocks"))
        .token(&viewer)
        .await
        .assert_ok()
        .assert_json_path("claims.0.last_page", 2);
    app.put(format!("/api/guideline-revisions/{revision}/blank-pages"))
        .token(&editor)
        .json(json!({ "blank_pages": [3] }))
        .await
        .assert_ok()
        .assert_json_path("blank_pages.0", 3);
    app.get(format!("/api/guideline-revisions/{revision}"))
        .token(&viewer)
        .await
        .assert_ok();
    app.delete(format!("/api/guideline-revisions/{revision}"))
        .token(&viewer)
        .await
        .assert_forbidden();

    Ok(())
}
