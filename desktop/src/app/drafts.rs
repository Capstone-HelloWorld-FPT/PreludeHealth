//! Working on a draft other people see too: sending what was extracted, opening what someone sent,
//! and saving each change to a block as it is made.

use gpui_kit::assets::IconName;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::menu::DropdownMenu;
use gpui_kit::component::sidebar::{SidebarGroup, SidebarMenu, SidebarMenuItem};
use gpui_kit::component::{Disableable, Icon};
use gpui_kit::*;
use uuid::Uuid;

use super::account::Account;
use super::chrome::menu_action;
use super::{DocTab, StudioApp};
use crate::drafts::{
    self, BlockChange, BlockStatus, BlockUpdate, NewDraft, OutlinePreview, PageClaim,
    RevisionStatus,
};
use crate::models::{EngineKind, ReviewBlock};
use crate::ui::{self, BadgeVariant};

/// The shared draft the open document belongs to.
pub(super) struct LinkedDraft {
    pub revision_id: i64,
    pub document_number: String,
    pub status: RevisionStatus,
    pub review_note: Option<String>,
    pub blank_pages: Vec<u32>,
    pub claims: Vec<PageClaim>,
    pub last_sync: Option<String>,
    pub outline: Option<OutlinePreview>,
    pub loading_outline: bool,
}

/// Kept until the draft exists, so that trying again doesn't start a second one.
pub(super) struct PendingImport {
    guideline_id: i64,
    key: String,
}

impl StudioApp {
    /// Reloads the guidelines and how far their drafts are.
    pub(super) fn load_library(&self, cx: &mut Context<Self>) {
        cx.spawn(async move |this, cx| {
            let loaded = cx
                .background_executor()
                .spawn(async move { drafts::guidelines() })
                .await;
            let _ = this.update(cx, |app, cx| {
                match loaded {
                    Ok(library) => app.library = library,
                    Err(err) => app.request_failed(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn unsent_blocks(&self) -> usize {
        self.doc
            .blocks
            .iter()
            .filter(|block| block.lock_version.is_none())
            .count()
    }

    fn start_draft(&mut self, guideline_id: i64, cx: &mut Context<Self>) {
        let Some(pdf) = self.doc.pdf_path.clone() else {
            return;
        };
        if self.sending || self.parsing {
            return;
        }
        let Some(guideline) = self.library.iter().find(|item| item.id == guideline_id) else {
            return;
        };
        let document_number = guideline.document_number.clone();
        let import_key = match &self.doc.pending_import {
            Some(pending) if pending.guideline_id == guideline_id => pending.key.clone(),
            _ => Uuid::new_v4().to_string(),
        };
        self.doc.pending_import = Some(PendingImport {
            guideline_id,
            key: import_key.clone(),
        });

        let last_page = self.doc.blocks.iter().map(|block| block.page).max();
        let draft = NewDraft {
            import_key,
            engine: match self.doc.blocks_engine {
                EngineKind::PaddleOcrVl18 => "paddleocr-vl-1.8",
                EngineKind::RustPdfInspector => "pdf-inspector",
            },
            engine_version: self.env.as_ref().and_then(|env| env.paddle_version.clone()),
            page_count: self.doc.total_pages.max(last_page.unwrap_or(1)),
            pdf,
            file_name: self.doc.file_name.clone().unwrap_or_default(),
        };

        self.sending = true;
        self.doc.editing_block_id = None;
        self.error_message = None;
        self.status_message = Some(format!("Đang gửi PDF cho {document_number}…"));
        cx.notify();

        cx.spawn(async move |this, cx| {
            let started = cx
                .background_executor()
                .spawn(async move { drafts::start(guideline_id, &draft) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match started {
                    Ok(revision_id) => {
                        app.doc.pending_import = None;
                        app.doc.draft = Some(LinkedDraft {
                            revision_id,
                            document_number,
                            status: RevisionStatus::Draft,
                            review_note: None,
                            blank_pages: Vec::new(),
                            claims: Vec::new(),
                            last_sync: None,
                            outline: None,
                            loading_outline: false,
                        });
                        app.send_unsent_blocks(cx);
                    }
                    Err(err) => app.sending_failed(err, cx),
                }
                cx.notify();
            });
        })
        .detach();
    }

    /// Opens a file picker for `guideline_id`, uploads the PDF immediately to create a shared
    /// draft on the server, and opens it in the workspace so anyone on the team can extract/edit.
    pub(super) fn create_shared_draft_with_pdf(
        &mut self,
        guideline_id: i64,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        if self.sending || self.parsing || self.file_dialog_open {
            return;
        }
        let Some(guideline) = self.library.iter().find(|item| item.id == guideline_id) else {
            return;
        };
        let document_number = guideline.document_number.clone();

        self.file_dialog_open = true;
        let dialog = rfd::AsyncFileDialog::new()
            .set_parent(&*window)
            .add_filter("PDF Guidelines", &["pdf"])
            .pick_file();
        cx.spawn(async move |this, cx| {
            let picked = dialog.await;
            let _ = this.update(cx, |app, cx| {
                app.file_dialog_open = false;
                let Some(file) = picked else {
                    return;
                };
                if app.sending || app.parsing {
                    return;
                }
                let path = file.path().to_path_buf();
                app.doc_tab = DocTab::Markdown;
                app.load_pdf(path.clone(), cx);
                app.sending = true;
                app.error_message = None;
                app.status_message = Some(format!(
                    "Đang tải file PDF lên tạo bản nháp chung cho {document_number}…"
                ));
                cx.notify();

                let file_name = app.doc.file_name.clone().unwrap_or_else(|| "guideline.pdf".to_owned());
                let engine = match app.engine {
                    EngineKind::PaddleOcrVl18 => "paddleocr-vl-1.8",
                    EngineKind::RustPdfInspector => "pdf-inspector",
                };
                let engine_version = app.env.as_ref().and_then(|env| env.paddle_version.clone());
                let import_key = Uuid::new_v4().to_string();
                let doc_num_bg = document_number.clone();

                cx.spawn(async move |this, cx| {
                    let created = cx
                        .background_executor()
                        .spawn(async move {
                            let rendered = crate::worker::render_pdf_page(&path, 1, 150, None)?;
                            let page_count = rendered.page_count.max(1);
                            let draft = NewDraft {
                                import_key,
                                engine,
                                engine_version,
                                page_count,
                                pdf: path,
                                file_name,
                            };
                            let revision_id = drafts::start(guideline_id, &draft)?;
                            Ok::<(i64, u32), String>((revision_id, page_count))
                        })
                        .await;
                    let _ = this.update(cx, |app, cx| {
                        app.sending = false;
                        match created {
                            Ok((revision_id, page_count)) => {
                                app.doc.total_pages = page_count;
                                app.doc.draft = Some(LinkedDraft {
                                    revision_id,
                                    document_number: doc_num_bg.clone(),
                                    status: RevisionStatus::Draft,
                                    review_note: None,
                                    blank_pages: Vec::new(),
                                    claims: Vec::new(),
                                    last_sync: None,
                                    outline: None,
                                    loading_outline: false,
                                });
                                app.status_message = Some(format!(
                                    "Đã tạo bản nháp chung {doc_num_bg} ({page_count} trang). Bấm Trích xuất để chia khối — kết quả sẽ tự động lưu lên máy chủ."
                                ));
                                app.load_library(cx);
                            }
                            Err(err) => {
                                app.status_message = None;
                                app.error_message = Some(err);
                            }
                        }
                        cx.notify();
                    });
                })
                .detach();
            });
        })
        .detach();
    }

    /// Sends page by page, marking what has arrived: after a failure, sending again carries on from
    /// there.
    pub(super) fn send_unsent_blocks(&mut self, cx: &mut Context<Self>) {
        let Some(draft) = &self.doc.draft else {
            return;
        };
        if self.sending || self.parsing {
            return;
        }
        let revision_id = draft.revision_id;
        let unsent: Vec<ReviewBlock> = self
            .doc
            .blocks
            .iter()
            .filter(|block| block.lock_version.is_none())
            .cloned()
            .collect();
        let total = unsent.len();

        self.sending = true;
        self.doc.editing_block_id = None;
        self.error_message = None;
        self.status_message = Some(format!("Đang gửi {total} khối…"));
        cx.notify();

        cx.spawn(async move |this, cx| {
            let mut sent = 0;
            for batch in drafts::batches(&unsent) {
                let (result, batch) = cx
                    .background_executor()
                    .spawn(async move { (drafts::send(revision_id, &batch), batch) })
                    .await;
                sent += batch.len();
                let going_on = this.update(cx, |app, cx| {
                    if let Err(err) = result {
                        app.sending_failed(err, cx);
                        return false;
                    }
                    for block in &mut app.doc.blocks {
                        if batch.iter().any(|sent| sent.id == block.id) {
                            block.lock_version = Some(1);
                        }
                    }
                    app.status_message = Some(format!("Đã gửi {sent}/{total} khối…"));
                    cx.notify();
                    true
                });
                if !matches!(going_on, Ok(true)) {
                    return;
                }
            }
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                app.status_message = Some(format!(
                    "Đã gửi {total} khối. Từ giờ mỗi lần sửa hoặc duyệt được lưu ngay vào bản nháp chung."
                ));
                app.load_library(cx);
                cx.notify();
            });
        })
        .detach();
    }

    fn sending_failed(&mut self, err: String, cx: &mut Context<Self>) {
        self.sending = false;
        self.status_message = Some("Chưa gửi xong. Bấm gửi lại để tiếp tục.".to_owned());
        self.error_message = Some(err);
        self.load_library(cx);
    }

    pub(super) fn clone_and_open_revision(
        &mut self,
        source_revision_id: i64,
        cx: &mut Context<Self>,
    ) {
        if self.sending || self.parsing {
            return;
        }
        self.sending = true;
        self.error_message = None;
        self.status_message =
            Some("Đang tạo bản nháp sửa đổi từ phiên bản đã phát hành…".to_owned());
        cx.notify();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::clone_revision(source_revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match result {
                    Ok(new_revision_id) => app.open_draft(new_revision_id, cx),
                    Err(err) => {
                        app.status_message = None;
                        app.error_message = Some(err);
                        cx.notify();
                    }
                }
            });
        })
        .detach();
    }

    pub(super) fn open_draft(&mut self, revision_id: i64, cx: &mut Context<Self>) {
        if self.sending || self.parsing {
            return;
        }
        self.sending = true;
        self.error_message = None;
        self.status_message = Some("Đang mở bản nháp…".to_owned());
        cx.notify();

        cx.spawn(async move |this, cx| {
            let opened = cx
                .background_executor()
                .spawn(async move { drafts::open(revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match opened {
                    Ok(opened) => {
                        app.load_pdf(opened.pdf, cx);
                        app.doc.file_name = Some(opened.file_name);
                        app.doc.total_pages = opened.page_count;
                        app.doc_tab = DocTab::Markdown;
                        app.status_message = Some(format!(
                            "Đã mở {} · {} khối. Mỗi lần sửa hoặc duyệt được lưu ngay vào workspace chung.",
                            opened.document_number,
                            opened.blocks.len()
                        ));
                        if let Some(page) = opened.blocks.first().map(|block| block.page)
                            && page != app.doc.current_page
                        {
                            app.request_render_page(page, cx);
                        }
                        app.doc.blocks = opened.blocks;
                        app.doc.draft = Some(LinkedDraft {
                            revision_id,
                            document_number: opened.document_number,
                            status: opened.status,
                            review_note: opened.review_note,
                            blank_pages: opened.blank_pages,
                            claims: opened.claims,
                            last_sync: None,
                            outline: None,
                            loading_outline: false,
                        });
                        app.sync_markdown_from_blocks(cx);
                    }
                    Err(err) => {
                        app.status_message = None;
                        app.error_message = Some(err);
                    }
                }
                app.load_library(cx);
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn load_outline(&mut self, revision_id: i64, cx: &mut Context<Self>) {
        if let Some(draft) = &mut self.doc.draft {
            draft.loading_outline = true;
        }
        self.error_message = None;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let loaded = cx
                .background_executor()
                .spawn(async move { drafts::outline(revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                if let Some(draft) = &mut app.doc.draft
                    && draft.revision_id == revision_id
                {
                    draft.loading_outline = false;
                    match loaded {
                        Ok(preview) => {
                            draft.blank_pages = preview.blank_pages.clone();
                            draft.outline = Some(preview);
                        }
                        Err(err) => app.error_message = Some(err),
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn submit_draft(&mut self, revision_id: i64, cx: &mut Context<Self>) {
        if self.sending {
            return;
        }
        self.sending = true;
        self.error_message = None;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::submit(revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match result {
                    Ok(()) => {
                        if let Some(draft) = &mut app.doc.draft
                            && draft.revision_id == revision_id
                        {
                            draft.status = RevisionStatus::InReview;
                            draft.review_note = None;
                            draft.claims.clear();
                        }
                        app.status_message = Some(
                            "Đã gửi duyệt thành công. Hồ sơ đang nằm trong Hàng đợi kiểm duyệt trên Web.".to_owned(),
                        );
                        app.load_library(cx);
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn withdraw_draft(&mut self, revision_id: i64, cx: &mut Context<Self>) {
        if self.sending {
            return;
        }
        self.sending = true;
        self.error_message = None;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::withdraw_submission(revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match result {
                    Ok(()) => {
                        if let Some(draft) = &mut app.doc.draft
                            && draft.revision_id == revision_id
                        {
                            draft.status = RevisionStatus::Draft;
                        }
                        app.status_message =
                            Some("Đã rút lại bản gửi duyệt về chế độ soạn thảo.".to_owned());
                        app.load_library(cx);
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn discard_open_draft(&mut self, cx: &mut Context<Self>) {
        let Some(revision_id) = self.doc.draft.as_ref().map(|d| d.revision_id) else {
            return;
        };
        if self.sending {
            return;
        }
        self.sending = true;
        self.error_message = None;
        cx.notify();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::discard(revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.sending = false;
                match result {
                    Ok(()) => {
                        app.doc.draft = None;
                        for block in &mut app.doc.blocks {
                            block.lock_version = None;
                        }
                        app.status_message = Some("Đã hủy bản nháp chung trên server.".to_owned());
                        app.load_library(cx);
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn toggle_blank_page(&mut self, page: u32, cx: &mut Context<Self>) {
        let Some(draft) = &self.doc.draft else {
            return;
        };
        let revision_id = draft.revision_id;
        let mut pages = draft.blank_pages.clone();
        if let Some(pos) = pages.iter().position(|&p| p == page) {
            pages.remove(pos);
        } else {
            pages.push(page);
            pages.sort_unstable();
            pages.dedup();
        }
        let payload = pages.clone();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::update_blank_pages(revision_id, &payload) })
                .await;
            let _ = this.update(cx, |app, cx| {
                match result {
                    Ok(updated) => {
                        if let Some(draft) = &mut app.doc.draft
                            && draft.revision_id == revision_id
                        {
                            draft.blank_pages = updated;
                        }
                        app.status_message = Some(format!(
                            "Đã cập nhật đánh dấu trang trắng cho trang {page}."
                        ));
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn claim_current_range(&mut self, cx: &mut Context<Self>) {
        let Some(draft) = &self.doc.draft else {
            return;
        };
        let revision_id = draft.revision_id;
        let first_page = self.doc.current_page.max(1);
        let max_page = self.doc.total_pages.max(first_page);
        let last_page = (first_page + 9).min(max_page);

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::claim_pages(revision_id, first_page, last_page) })
                .await;
            let _ = this.update(cx, |app, cx| {
                match result {
                    Ok(claims) => {
                        if let Some(draft) = &mut app.doc.draft
                            && draft.revision_id == revision_id
                        {
                            draft.claims = claims;
                        }
                        app.status_message = Some(format!(
                            "Đã nhận cụm trang {first_page}–{last_page} (hiệu lực 30 phút)."
                        ));
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn release_my_claim(&mut self, cx: &mut Context<Self>) {
        let Some(revision_id) = self.doc.draft.as_ref().map(|d| d.revision_id) else {
            return;
        };
        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::release_claim(revision_id) })
                .await;
            let _ = this.update(cx, |app, cx| {
                match result {
                    Ok(()) => {
                        app.sync_shared_draft(true, cx);
                        app.status_message = Some("Đã trả lại cụm trang đang nhận.".to_owned());
                    }
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    /// Delta sync: fetches blocks changed by teammates since `last_sync` and refreshes claims.
    pub(super) fn sync_shared_draft(&mut self, silent: bool, cx: &mut Context<Self>) {
        let Some(draft) = &self.doc.draft else {
            return;
        };
        let revision_id = draft.revision_id;
        let since = draft.last_sync.clone();

        cx.spawn(async move |this, cx| {
            let result = cx
                .background_executor()
                .spawn(async move { drafts::sync_blocks(revision_id, since.as_deref()) })
                .await;
            let _ = this.update(cx, |app, cx| match result {
                Ok(delta) => {
                    if let Some(draft) = &mut app.doc.draft
                        && draft.revision_id == revision_id
                    {
                        draft.claims = delta.claims;
                        draft.status = delta.revision_status;
                        draft.review_note = delta.review_note;
                        draft.blank_pages = delta.blank_pages;
                        draft.last_sync = Some(delta.server_time);
                    }
                    let mut changed = false;
                    for incoming in delta.blocks {
                        if app.doc.editing_block_id.as_deref() == Some(incoming.id.as_str()) {
                            continue;
                        }
                        if let Some(existing) =
                            app.doc.blocks.iter_mut().find(|b| b.id == incoming.id)
                        {
                            *existing = incoming;
                        } else {
                            app.doc.blocks.push(incoming);
                        }
                        changed = true;
                    }
                    if changed {
                        app.doc.blocks.sort_by_key(|b| (b.page, b.index));
                        app.sync_markdown_from_blocks(cx);
                    } else {
                        cx.notify();
                    }
                }
                Err(err) => {
                    if !silent {
                        app.error_message = Some(err);
                        cx.notify();
                    }
                }
            });
        })
        .detach();
    }

    pub(super) fn jump_to_page_in_markdown(&mut self, page: u32, cx: &mut Context<Self>) {
        self.doc_tab = DocTab::Markdown;
        if page != self.doc.current_page {
            self.request_render_page(page, cx);
        }
        if let Some(ix) = self
            .doc
            .trace_rows
            .iter()
            .position(|row| matches!(row, super::TraceRow::Page(p) if *p == page))
        {
            self.trace_list.scroll_to_reveal_item(ix);
        }
        cx.notify();
    }

    /// Changes a block: here only until it is sent, and through the backend from then on.
    pub(super) fn change_block(
        &mut self,
        block_id: &str,
        change: BlockChange,
        cx: &mut Context<Self>,
    ) {
        if self.sending || self.doc.saving_blocks.contains(block_id) {
            return;
        }
        let Some(block) = self
            .doc
            .blocks
            .iter_mut()
            .find(|block| block.id == block_id)
        else {
            return;
        };
        let Some(lock_version) = block.lock_version else {
            apply(block, change);
            if self.doc.editing_block_id.as_deref() == Some(block_id) {
                self.doc.editing_block_id = None;
            }
            self.sync_markdown_from_blocks(cx);
            return;
        };

        let id = block_id.to_owned();
        self.doc.saving_blocks.insert(id.clone());
        cx.notify();

        cx.spawn(async move |this, cx| {
            let request = (id.clone(), change.clone());
            let result = cx
                .background_executor()
                .spawn(async move { drafts::update(&request.0, lock_version, &request.1) })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.doc.saving_blocks.remove(&id);
                app.block_saved(&id, &change, result, cx);
            });
        })
        .detach();
    }

    fn block_saved(
        &mut self,
        id: &str,
        change: &BlockChange,
        result: Result<BlockUpdate, String>,
        cx: &mut Context<Self>,
    ) {
        let editing = self.doc.editing_block_id.as_deref() == Some(id);
        let current = match result {
            Ok(BlockUpdate::Saved(block)) => {
                if editing && self.doc.conflicted_block_id.take().is_some() {
                    self.error_message = None;
                }
                // Anything typed while this was being saved still has to be saved.
                let typed = self.block_editor.read(cx).value().to_string();
                if editing && change.markdown.as_ref() == Some(&typed) {
                    self.doc.editing_block_id = None;
                }
                block
            }
            Ok(BlockUpdate::Stale(block)) => {
                self.error_message = Some(if editing {
                    self.doc.conflicted_block_id = Some(id.to_owned());
                    "Người khác vừa sửa khối này nên bản của bạn chưa được lưu. So với bản hiện tại bên dưới ô sửa, rồi lưu lại.".to_owned()
                } else {
                    "Người khác vừa thay đổi khối này. Bản mới đã được tải về; hãy xem lại rồi làm tiếp.".to_owned()
                });
                block
            }
            Err(err) => {
                self.request_failed(err);
                cx.notify();
                return;
            }
        };
        if let Some(block) = self.doc.blocks.iter_mut().find(|block| block.id == id) {
            *block = current;
        }
        self.sync_markdown_from_blocks(cx);
    }

    /// The one way to the web: uploads the document to a guideline, or what a later
    /// extraction added to its draft. Shown as soon as there is anything to upload.
    pub(super) fn render_send_button(&self, cx: &mut Context<Self>) -> Option<AnyElement> {
        if self.doc.blocks.is_empty() {
            return None;
        }
        let unsent = self.unsent_blocks();
        let send = ui::button("send-draft")
            .icon(Icon::new(IconName::FileUp))
            .disabled(self.sending || self.parsing || unsent == 0);
        if unsent == 0 {
            if let Some(draft) = &self.doc.draft
                && draft.status == RevisionStatus::Draft
                && self.doc_tab != DocTab::Outline
            {
                let rev_id = draft.revision_id;
                return Some(
                    ui::button("go-submit-outline")
                        .primary()
                        .icon(Icon::new(IconName::Send))
                        .label("Kiểm tra & Gửi duyệt")
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.doc_tab = DocTab::Outline;
                            this.doc.editing_block_id = None;
                            this.load_outline(rev_id, cx);
                            cx.notify();
                        }))
                        .into_any_element(),
                );
            }
            return None;
        }
        let send = send.primary();
        if self.doc.draft.is_some() {
            return Some(
                send.label(format!("Tải lên {unsent} khối mới"))
                    .on_click(cx.listener(|this, _, _, cx| this.send_unsent_blocks(cx)))
                    .into_any_element(),
            );
        }

        let this = cx.entity().downgrade();
        let choices: Vec<(i64, String)> = self
            .library
            .iter()
            .filter(|guideline| guideline.draft.is_none())
            .map(|guideline| {
                let year = guideline.issued_on.get(..4).unwrap_or_default();
                let label = format!(
                    "{} ({year}) · {}",
                    guideline.document_number, guideline.title
                );
                (guideline.id, label)
            })
            .collect();
        Some(
            send.label("Tải lên")
                .dropdown_caret(true)
                .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                    let menu = ui::menu(menu)
                        .min_w(px(280.))
                        .max_w(px(640.))
                        .max_h(px(420.))
                        .scrollable(true)
                        .item(ui::menu_label("PDF này thuộc quyết định nào?"));
                    choices
                        .iter()
                        .fold(menu, |menu, (id, label)| {
                            let id = *id;
                            menu.item(menu_action(&this, label.clone(), move |app, _, cx| {
                                app.start_draft(id, cx);
                            }))
                        })
                        .separator()
                        .item(menu_action(
                            &this,
                            "Thêm quyết định mới trong Studio…",
                            |app, window, cx| {
                                app.open_new_guideline_form(window, cx);
                            },
                        ))
                        .item(menu_action(
                            &this,
                            "Tải lại danh sách",
                            |app, _, cx| {
                                app.load_library(cx);
                            },
                        ))
                })
                .into_any_element(),
        )
    }

    pub(super) fn render_drafts_group(
        &self,
        cx: &mut Context<Self>,
    ) -> Option<SidebarGroup<SidebarMenu>> {
        if !matches!(self.account, Account::SignedIn(_)) {
            return None;
        }
        let active_drafts: Vec<_> = self
            .library
            .iter()
            .filter_map(|guideline| Some((guideline, guideline.draft.as_ref()?)))
            .filter(|(_, draft)| {
                matches!(
                    draft.status,
                    RevisionStatus::Draft | RevisionStatus::InReview
                )
            })
            .collect();
        if active_drafts.is_empty() {
            return None;
        }
        let open = self.doc.draft.as_ref().map(|draft| draft.revision_id);
        let menu =
            active_drafts
                .into_iter()
                .fold(SidebarMenu::new(), |menu, (guideline, draft)| {
                    let rev_id = draft.revision_id;
                    let (approved, total) = if open == Some(rev_id) {
                        self.review_progress()
                    } else {
                        (draft.approved, draft.blocks)
                    };
                    let (badge_text, badge_variant) = match draft.status {
                        RevisionStatus::Draft if draft.has_review_note => {
                            ("Cần sửa".to_owned(), BadgeVariant::Destructive)
                        }
                        RevisionStatus::InReview => ("Chờ duyệt".to_owned(), BadgeVariant::Accent),
                        _ => (format!("{approved}/{total}"), BadgeVariant::Secondary),
                    };
                    menu.child(
                        SidebarMenuItem::new(guideline.document_number.clone())
                            .icon(Icon::new(IconName::Layers))
                            .active(open == Some(rev_id))
                            .suffix(move |_, _| ui::badge(badge_text.clone(), badge_variant))
                            .on_click(cx.listener(move |this, _, window, cx| {
                                this.leave_document(window, cx, move |app, _, cx| {
                                    app.open_draft(rev_id, cx);
                                });
                            })),
                    )
                });
        Some(SidebarGroup::new("Bản nháp chung").child(menu))
    }
}

/// What the backend does with the same change. New text needs approving again.
fn apply(block: &mut ReviewBlock, change: BlockChange) {
    if let Some(markdown) = change.markdown {
        if markdown != block.markdown {
            block.reviewed = false;
        }
        block.markdown = markdown;
    }
    if let Some(status) = change.status {
        block.excluded = status == BlockStatus::Excluded;
        block.reviewed = status == BlockStatus::Approved;
    }
    if let Some(stitch_mode) = change.stitch_mode {
        block.continues_previous = stitch_mode.to_opt();
    }
}
