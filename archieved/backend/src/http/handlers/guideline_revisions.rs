use laravel::http::{Created, NoContent, UploadedFile};
use laravel::prelude::*;
use laravel::storage;
use laravel::str::Uuid;
use serde_json::{Value, json};
use sha2::{Digest, Sha256};

use crate::config::filesystems::PRIVATE_DISK;
use crate::models::{Account, Guideline, GuidelineBlock, GuidelineFile, GuidelinePolicy, GuidelineRevision};
use crate::services::guideline_drafts::{self, NewDraft};

#[laravel::input]
#[validate(authorize(GuidelinePolicy::create))]
pub struct StoreRevision {
    /// Chosen by the Studio and sent again on a retry, which then finds the draft it already started.
    #[validate(required)]
    pub import_key: Uuid,
    #[validate(required, max_length(50))]
    pub engine: String,
    #[validate(max_length(50))]
    pub engine_version: Option<String>,
    #[validate(required, min_value(1), max_value(5000))]
    pub page_count: i32,
    #[validate(required, mimes("pdf"), max_kilobytes(65536))]
    pub file: UploadedFile,
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    guideline: Guideline,
    Valid(input): Valid<StoreRevision>,
) -> laravel::Result<Created<Value>> {
    let pdf = input.file.bytes().await?;
    let size_bytes = i64::try_from(pdf.len())?;
    let sha256 = hex::encode(Sha256::digest(&pdf));
    storage::disk(PRIVATE_DISK)?
        .put(&guideline_drafts::file_path(&sha256), pdf)
        .await?;

    let draft = NewDraft {
        import_key: input.import_key,
        engine: input.engine,
        engine_version: input.engine_version,
        sha256,
        file_name: input.file.client_name().chars().take(255).collect(),
        size_bytes,
        page_count: input.page_count,
    };
    let revision = guideline_drafts::start(&guideline, &account, draft).await?;

    Ok(Created(json!({ "revision": revision })))
}

pub async fn show(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<Json<Value>> {
    account.authorize(GuidelinePolicy::view_any, ()).await?;

    let guideline = Guideline::find(revision.guideline_id).await?.or_abort(404)?;
    let file = GuidelineFile::find(revision.guideline_file_id).await?.or_abort(404)?;
    let blocks = GuidelineBlock::query()
        .filter(GuidelineBlock::revision_id.eq(revision.id))
        .order_by(GuidelineBlock::page.asc())
        .order_by(GuidelineBlock::position.asc())
        .get()
        .await?;

    let claims = guideline_drafts::active_claims(revision.id).await?;

    Ok(Json(json!({
        "revision": revision,
        "guideline": guideline,
        "file": file,
        "blocks": blocks,
        "claims": claims,
    })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    revision: GuidelineRevision,
) -> laravel::Result<NoContent> {
    account.authorize(GuidelinePolicy::create, ()).await?;
    guideline_drafts::discard(&revision).await?;

    Ok(NoContent)
}
