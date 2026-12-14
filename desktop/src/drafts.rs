//! Shared drafts on the Prelude backend: the guidelines they belong to, and their blocks. Several
//! people may work on one draft; `lock_version` is how the backend notices that a change was made
//! to text someone else has since changed. Everything here blocks; call it from the background
//! executor.

use std::fs::{self, File};
use std::io;
use std::path::{Path, PathBuf};
use std::time::Duration;

use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use ureq::http::Response;
use ureq::unversioned::multipart::{Form, Part};
use ureq::{Body, RequestBuilder};

use crate::account::{SERVER, access_token, agent};
use crate::models::ReviewBlock;
use crate::worker::data_dir;

const TRANSFER_TIMEOUT: Duration = Duration::from_secs(5 * 60);
/// The backend takes up to 1,000 blocks at once; pages are never split between requests.
const BLOCKS_PER_REQUEST: usize = 300;

const CONFLICT: &str = "Bản nháp này đã đóng hoặc đã có những trang bạn gửi. Hãy tải lại danh sách rồi mở lại bản nháp.";

#[derive(Debug, Clone, Deserialize)]
pub struct Guideline {
    pub id: i64,
    pub document_number: String,
    pub title: String,
    pub issued_on: String,
    pub draft: Option<DraftProgress>,
}

#[derive(Debug, Clone, Copy, Deserialize)]
pub struct DraftProgress {
    pub revision_id: i64,
    pub status: RevisionStatus,
    pub blocks: usize,
    pub approved: usize,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum RevisionStatus {
    Draft,
    /// Its review is closed; it can be reopened on the web.
    Approved,
}

pub struct NewDraft {
    /// Sent again on a retry, so that the backend finds the draft it already started.
    pub import_key: String,
    pub engine: &'static str,
    pub engine_version: Option<String>,
    pub page_count: u32,
    pub pdf: PathBuf,
    pub file_name: String,
}

pub struct OpenedDraft {
    pub document_number: String,
    pub pdf: PathBuf,
    pub file_name: String,
    pub page_count: u32,
    pub blocks: Vec<ReviewBlock>,
}

#[derive(Debug, Clone, Default, Serialize)]
pub struct BlockChange {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub markdown: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub status: Option<BlockStatus>,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum BlockStatus {
    Pending,
    Approved,
    Excluded,
}

pub enum BlockUpdate {
    Saved(ReviewBlock),
    /// Someone else changed it first; this is how it stands now.
    Stale(ReviewBlock),
}

#[derive(Deserialize)]
struct SharedBlock {
    id: String,
    page: u32,
    position: u32,
    kind: String,
    bbox: [f32; 4],
    raw_markdown: String,
    markdown: String,
    status: BlockStatus,
    lock_version: i32,
}

impl From<SharedBlock> for ReviewBlock {
    fn from(block: SharedBlock) -> Self {
        Self {
            id: block.id,
            page: block.page,
            index: block.position,
            block_type: block.kind,
            bbox: block.bbox,
            markdown: block.markdown,
            raw_markdown: block.raw_markdown,
            excluded: block.status == BlockStatus::Excluded,
            reviewed: block.status == BlockStatus::Approved,
            lock_version: Some(block.lock_version),
        }
    }
}

pub fn guidelines() -> Result<Vec<Guideline>, String> {
    #[derive(Deserialize)]
    struct Library {
        guidelines: Vec<Guideline>,
    }
    let library: Library = read(get("/api/guidelines")?.call())?;
    Ok(library.guidelines)
}

/// Uploads the PDF and starts the guideline's draft. Returns the revision's id.
pub fn start(guideline_id: i64, draft: &NewDraft) -> Result<i64, String> {
    #[derive(Deserialize)]
    struct Started {
        revision: Revision,
    }
    #[derive(Deserialize)]
    struct Revision {
        id: i64,
    }

    let page_count = draft.page_count.to_string();
    let pdf = Part::file(&draft.pdf)
        .and_then(|part| {
            part.file_name(&draft.file_name)
                .mime_str("application/pdf")
                .map_err(io::Error::other)
        })
        .map_err(|err| format!("Không đọc được file PDF: {err}"))?;
    let mut form = Form::new()
        .text("import_key", &draft.import_key)
        .text("engine", draft.engine)
        .text("page_count", &page_count);
    if let Some(version) = &draft.engine_version {
        form = form.text("engine_version", version);
    }

    let response = post(&format!("/api/guidelines/{guideline_id}/revisions"))?
        .config()
        .timeout_global(Some(TRANSFER_TIMEOUT))
        .build()
        .send(form.part("file", pdf))
        .map_err(connection_error)?;
    if response.status() == 409 {
        return Err(
            "Quyết định này đã có bản nháp chung. Hãy mở nó từ thanh bên thay vì gửi bản mới."
                .to_owned(),
        );
    }
    let started: Started = read(Ok(response))?;
    Ok(started.revision.id)
}

/// Splits blocks, in page order, into requests of whole pages.
pub fn batches(blocks: &[ReviewBlock]) -> Vec<Vec<ReviewBlock>> {
    let mut batches: Vec<Vec<ReviewBlock>> = Vec::new();
    for page in blocks.chunk_by(|a, b| a.page == b.page) {
        match batches.last_mut() {
            Some(batch) if batch.len() + page.len() <= BLOCKS_PER_REQUEST => {
                batch.extend_from_slice(page);
            }
            _ => batches.push(page.to_vec()),
        }
    }
    batches
}

pub fn send(revision_id: i64, blocks: &[ReviewBlock]) -> Result<(), String> {
    let blocks: Vec<Value> = blocks.iter().map(payload).collect();
    expect_success(
        post(&format!("/api/guideline-revisions/{revision_id}/blocks"))?
            .config()
            .timeout_global(Some(TRANSFER_TIMEOUT))
            .build()
            .send_json(json!({ "blocks": blocks })),
    )
    .map(|_| ())
}

fn payload(block: &ReviewBlock) -> Value {
    json!({
        "id": block.id,
        "page": block.page,
        "position": block.index,
        "kind": kind(&block.block_type),
        "bbox": block.bbox,
        "raw_markdown": block.raw_markdown,
        "markdown": block.markdown,
        "status": status(block),
    })
}

fn status(block: &ReviewBlock) -> BlockStatus {
    if block.excluded {
        BlockStatus::Excluded
    } else if block.reviewed && !block.markdown.trim().is_empty() {
        BlockStatus::Approved
    } else {
        BlockStatus::Pending
    }
}

/// MinerU has more block types than a review needs to tell apart.
fn kind(block_type: &str) -> &str {
    match block_type {
        "title" | "doc_title" | "paragraph_title" => "title",
        "list" | "table" | "image" | "equation" | "index" => block_type,
        _ => "text",
    }
}

pub fn open(revision_id: i64) -> Result<OpenedDraft, String> {
    #[derive(Deserialize)]
    struct Draft {
        guideline: Decree,
        file: Pdf,
        blocks: Vec<SharedBlock>,
    }
    #[derive(Deserialize)]
    struct Decree {
        document_number: String,
    }
    #[derive(Deserialize)]
    struct Pdf {
        id: i64,
        sha256: String,
        original_name: String,
        page_count: u32,
    }

    let draft: Draft = read(
        get(&format!("/api/guideline-revisions/{revision_id}"))?
            .config()
            .timeout_global(Some(TRANSFER_TIMEOUT))
            .build()
            .call(),
    )?;
    let pdf = data_dir()
        .join("drafts")
        .join(format!("{}.pdf", draft.file.sha256));
    if !pdf.exists() {
        download(draft.file.id, &pdf)?;
    }

    Ok(OpenedDraft {
        document_number: draft.guideline.document_number,
        pdf,
        file_name: draft.file.original_name,
        page_count: draft.file.page_count,
        blocks: draft.blocks.into_iter().map(Into::into).collect(),
    })
}

/// Under another name until complete, so that a dropped connection can't leave half a PDF behind.
fn download(file_id: i64, target: &Path) -> Result<(), String> {
    let response = expect_success(
        get(&format!("/api/guideline-files/{file_id}"))?
            .config()
            .timeout_global(Some(TRANSFER_TIMEOUT))
            .build()
            .call(),
    )?;
    let partial = target.with_extension("part");
    target
        .parent()
        .map_or(Ok(()), fs::create_dir_all)
        .and_then(|()| File::create(&partial))
        .and_then(|mut file| io::copy(&mut response.into_body().into_reader(), &mut file))
        .and_then(|_| fs::rename(&partial, target))
        .map_err(|err| format!("Không tải được file PDF: {err}"))
}

pub fn update(id: &str, lock_version: i32, change: &BlockChange) -> Result<BlockUpdate, String> {
    #[derive(Serialize)]
    struct Update<'a> {
        lock_version: i32,
        #[serde(flatten)]
        change: &'a BlockChange,
    }
    #[derive(Deserialize)]
    struct Updated {
        block: SharedBlock,
    }

    let mut response = request("PATCH", &format!("/api/guideline-blocks/{id}"))?
        .send_json(Update {
            lock_version,
            change,
        })
        .map_err(connection_error)?;
    // A closed draft answers 409 too, but has no block to show for it.
    if response.status() == 409 {
        let body: Value = response.body_mut().read_json().map_err(unreadable)?;
        return match serde_json::from_value::<Updated>(body) {
            Ok(current) => Ok(BlockUpdate::Stale(current.block.into())),
            Err(_) => Err(CONFLICT.to_owned()),
        };
    }
    let saved: Updated = read(Ok(response))?;
    Ok(BlockUpdate::Saved(saved.block.into()))
}

fn get(path: &str) -> Result<RequestBuilder<ureq::typestate::WithoutBody>, String> {
    Ok(agent()
        .get(format!("{}{path}", *SERVER))
        .header("Accept", "application/json")
        .header("Authorization", format!("Bearer {}", access_token()?)))
}

fn post(path: &str) -> Result<RequestBuilder<ureq::typestate::WithBody>, String> {
    request("POST", path)
}

fn request(method: &str, path: &str) -> Result<RequestBuilder<ureq::typestate::WithBody>, String> {
    let url = format!("{}{path}", *SERVER);
    let request = if method == "PATCH" {
        agent().patch(url)
    } else {
        agent().post(url)
    };
    Ok(request
        .header("Accept", "application/json")
        .header("Authorization", format!("Bearer {}", access_token()?)))
}

fn read<T: serde::de::DeserializeOwned>(
    response: Result<Response<Body>, ureq::Error>,
) -> Result<T, String> {
    expect_success(response)?
        .body_mut()
        .with_config()
        // Every block of a long guideline comes at once, beyond ureq's default of 10 MB.
        .limit(200 * 1024 * 1024)
        .read_json()
        .map_err(unreadable)
}

fn expect_success(response: Result<Response<Body>, ureq::Error>) -> Result<Response<Body>, String> {
    let mut response = response.map_err(connection_error)?;
    let status = response.status();
    if status.is_success() {
        return Ok(response);
    }
    let reason = response
        .body_mut()
        .read_json::<Value>()
        .ok()
        .and_then(|body| reason(&body));
    Err(match (status.as_u16(), reason) {
        (401, _) => "Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.".to_owned(),
        (403, _) => "Tài khoản của bạn không có quyền làm việc này.".to_owned(),
        (409, _) => CONFLICT.to_owned(),
        (400..500, Some(reason)) => format!("Prelude từ chối: {reason}"),
        (status, _) => format!("Prelude đang gặp lỗi (mã {status}). Hãy thử lại."),
    })
}

/// The first field's message when there is one: the general message only counts them.
fn reason(body: &Value) -> Option<String> {
    let field = body["errors"]
        .as_object()
        .and_then(|errors| errors.values().next())
        .and_then(|messages| messages[0].as_str());
    field
        .or_else(|| body["message"].as_str())
        .map(str::to_owned)
}

#[allow(clippy::needless_pass_by_value)] // the shape `map_err` wants
fn connection_error(err: ureq::Error) -> String {
    format!("Không kết nối được tới Prelude: {err}")
}

#[allow(clippy::needless_pass_by_value)] // the shape `map_err` wants
fn unreadable(err: ureq::Error) -> String {
    format!("Prelude trả về dữ liệu không đọc được: {err}")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn block(page: u32, index: u32) -> ReviewBlock {
        ReviewBlock {
            id: format!("{page}-{index}"),
            page,
            index,
            block_type: "text".to_owned(),
            bbox: [0., 0., 1., 1.],
            markdown: "Đại cương".to_owned(),
            raw_markdown: "Đại cương".to_owned(),
            excluded: false,
            reviewed: false,
            lock_version: None,
        }
    }

    #[test]
    fn never_splits_a_page_between_requests() {
        let blocks: Vec<_> = (1..=5)
            .flat_map(|page| (0..120).map(move |index| block(page, index)))
            .collect();

        let batches = batches(&blocks);

        assert_eq!(
            batches.iter().map(Vec::len).collect::<Vec<_>>(),
            [240, 240, 120]
        );
        assert!(
            batches
                .windows(2)
                .all(|pair| pair[0].last().map(|b| b.page) < pair[1].first().map(|b| b.page))
        );
    }

    #[test]
    fn sends_only_statuses_the_backend_accepts() {
        let mut empty = block(1, 0);
        empty.reviewed = true;
        assert_eq!(status(&empty), BlockStatus::Approved);
        empty.markdown = "  ".to_owned();
        assert_eq!(status(&empty), BlockStatus::Pending);
        empty.excluded = true;
        assert_eq!(status(&empty), BlockStatus::Excluded);
        assert_eq!(kind("paragraph_title"), "title");
        assert_eq!(kind("doc_title"), "title");
        assert_eq!(kind("chart"), "text");
    }

    #[test]
    fn heading_levels_change_without_touching_the_text() {
        let mut title = block(1, 0);
        assert_eq!(title.heading_level(), None);
        title.markdown = title.with_heading_level(Some(2));
        assert_eq!(title.markdown, "## Đại cương");
        assert_eq!(title.heading_level(), Some(2));
        assert_eq!(title.with_heading_level(Some(1)), "# Đại cương");
        assert_eq!(title.with_heading_level(None), "Đại cương");
    }
}
