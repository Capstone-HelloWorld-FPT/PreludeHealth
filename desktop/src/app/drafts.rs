//! Working on a draft other people see too: sending what was extracted, opening what someone sent,
//! and saving each change to a block as it is made.

use gpui_kit::assets::IconName;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::menu::{DropdownMenu, PopupMenuItem};
use gpui_kit::component::sidebar::{SidebarGroup, SidebarMenu, SidebarMenuItem};
use gpui_kit::component::{Disableable, Icon};
use gpui_kit::*;
use uuid::Uuid;

use super::StudioApp;
use super::account::Account;
use super::chrome::{button, count_badge, menu_action};
use crate::account::SERVER;
use crate::drafts::{self, BlockChange, BlockStatus, BlockUpdate, NewDraft, RevisionStatus};
use crate::models::{EngineKind, ReviewBlock};
use crate::theme::{GRAPHITE, SECONDARY};

/// The shared draft the open document belongs to.
pub(super) struct LinkedDraft {
    pub revision_id: i64,
    pub document_number: String,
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
                    Err(err) => app.error_message = Some(err),
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn unsent_blocks(&self) -> usize {
        self.blocks
            .iter()
            .filter(|block| block.lock_version.is_none())
            .count()
    }

    fn start_draft(&mut self, guideline_id: i64, cx: &mut Context<Self>) {
        let Some(pdf) = self.pdf_path.clone() else {
            return;
        };
        if self.sending || self.parsing {
            return;
        }
        let Some(guideline) = self.library.iter().find(|item| item.id == guideline_id) else {
            return;
        };
        let document_number = guideline.document_number.clone();
        let import_key = match &self.pending_import {
            Some(pending) if pending.guideline_id == guideline_id => pending.key.clone(),
            _ => Uuid::new_v4().to_string(),
        };
        self.pending_import = Some(PendingImport {
            guideline_id,
            key: import_key.clone(),
        });

        let last_page = self.blocks.iter().map(|block| block.page).max();
        let draft = NewDraft {
            import_key,
            engine: match self.blocks_engine {
                EngineKind::MinerUStandard => "mineru-standard",
                EngineKind::MinerUAdvanced => "mineru-advanced",
                EngineKind::MinerUFlash => "mineru-flash",
                EngineKind::RustPdfInspector => "pdf-inspector",
            },
            engine_version: self.env.as_ref().and_then(|env| env.mineru_version.clone()),
            page_count: self.total_pages.max(last_page.unwrap_or(1)),
            pdf,
            file_name: self.file_name.clone().unwrap_or_default(),
        };

        self.sending = true;
        self.editing_block_id = None;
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
                        app.pending_import = None;
                        app.draft = Some(LinkedDraft {
                            revision_id,
                            document_number,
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

    /// Sends page by page, marking what has arrived: after a failure, sending again carries on from
    /// there.
    fn send_unsent_blocks(&mut self, cx: &mut Context<Self>) {
        let Some(draft) = &self.draft else {
            return;
        };
        if self.sending || self.parsing {
            return;
        }
        let revision_id = draft.revision_id;
        let unsent: Vec<ReviewBlock> = self
            .blocks
            .iter()
            .filter(|block| block.lock_version.is_none())
            .cloned()
            .collect();
        let total = unsent.len();

        self.sending = true;
        self.editing_block_id = None;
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
                    for block in &mut app.blocks {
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

    fn open_draft(&mut self, revision_id: i64, window: &mut Window, cx: &mut Context<Self>) {
        if self.sending || self.parsing {
            return;
        }
        if self.unsent_blocks() > 0 && self.discard_unsent_for != Some(revision_id) {
            self.discard_unsent_for = Some(revision_id);
            self.error_message = Some(format!(
                "Tài liệu đang mở có {} khối chưa gửi và sẽ mất nếu mở bản nháp khác. Bấm lần nữa để vẫn mở.",
                self.unsent_blocks()
            ));
            cx.notify();
            return;
        }
        self.discard_unsent_for = None;
        self.sending = true;
        self.error_message = None;
        self.status_message = Some("Đang mở bản nháp…".to_owned());
        cx.notify();

        cx.spawn_in(window, async move |this, cx| {
            let opened = cx
                .background_executor()
                .spawn(async move { drafts::open(revision_id) })
                .await;
            let _ = this.update_in(cx, |app, window, cx| {
                app.sending = false;
                match opened {
                    Ok(opened) => {
                        app.load_pdf(opened.pdf, window, cx);
                        app.file_name = Some(opened.file_name);
                        app.total_pages = opened.page_count;
                        app.status_message = Some(format!(
                            "Đã mở bản nháp {} · {} khối. Mỗi lần sửa hoặc duyệt được lưu ngay.",
                            opened.document_number,
                            opened.blocks.len()
                        ));
                        if let Some(page) = opened.blocks.first().map(|block| block.page)
                            && page != app.current_page
                        {
                            app.request_render_page(page, cx);
                        }
                        app.blocks = opened.blocks;
                        app.draft = Some(LinkedDraft {
                            revision_id,
                            document_number: opened.document_number,
                        });
                        app.sync_markdown_from_blocks(window, cx);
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

    /// Changes a block: here only until it is sent, and through the backend from then on.
    pub(super) fn change_block(
        &mut self,
        block_id: &str,
        change: BlockChange,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        if self.sending || self.saving_blocks.contains(block_id) {
            return;
        }
        let Some(block) = self.blocks.iter_mut().find(|block| block.id == block_id) else {
            return;
        };
        let Some(lock_version) = block.lock_version else {
            apply(block, change);
            if self.editing_block_id.as_deref() == Some(block_id) {
                self.editing_block_id = None;
            }
            self.sync_markdown_from_blocks(window, cx);
            return;
        };

        let id = block_id.to_owned();
        self.saving_blocks.insert(id.clone());
        cx.notify();

        cx.spawn_in(window, async move |this, cx| {
            let request = (id.clone(), change.clone());
            let result = cx
                .background_executor()
                .spawn(async move { drafts::update(&request.0, lock_version, &request.1) })
                .await;
            let _ = this.update_in(cx, |app, window, cx| {
                app.saving_blocks.remove(&id);
                app.block_saved(&id, &change, result, window, cx);
            });
        })
        .detach();
    }

    fn block_saved(
        &mut self,
        id: &str,
        change: &BlockChange,
        result: Result<BlockUpdate, String>,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let editing = self.editing_block_id.as_deref() == Some(id);
        let current = match result {
            Ok(BlockUpdate::Saved(block)) => {
                if editing && self.conflicted_block_id.take().is_some() {
                    self.error_message = None;
                }
                // Anything typed while this was being saved still has to be saved.
                let typed = self.block_editor.read(cx).value().to_string();
                if editing && change.markdown.as_ref() == Some(&typed) {
                    self.editing_block_id = None;
                }
                block
            }
            Ok(BlockUpdate::Stale(block)) => {
                self.error_message = Some(if editing {
                    self.conflicted_block_id = Some(id.to_owned());
                    "Người khác vừa sửa khối này nên bản của bạn chưa được lưu. So với bản hiện tại bên dưới ô sửa, rồi lưu lại.".to_owned()
                } else {
                    "Người khác vừa thay đổi khối này. Bản mới đã được tải về; hãy xem lại rồi làm tiếp.".to_owned()
                });
                block
            }
            Err(err) => {
                self.error_message = Some(err);
                cx.notify();
                return;
            }
        };
        if let Some(block) = self.blocks.iter_mut().find(|block| block.id == id) {
            *block = current;
        }
        self.sync_markdown_from_blocks(window, cx);
    }

    /// Sends the document to a guideline, or what a later extraction added to its draft.
    pub(super) fn render_send_button(&self, cx: &mut Context<Self>) -> Option<AnyElement> {
        let unsent = self.unsent_blocks();
        if unsent == 0 || !matches!(self.account, Account::SignedIn(_)) {
            return None;
        }
        let busy = self.sending || self.parsing;
        let send = button("send-draft")
            .primary()
            .icon(Icon::new(IconName::FileUp))
            .disabled(busy);
        if self.draft.is_some() {
            return Some(
                send.label(format!("Gửi {unsent} khối mới"))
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
            send.label("Gửi lên")
                .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                    let menu = menu
                        .min_w(px(280.))
                        .max_w(px(640.))
                        .max_h(px(420.))
                        .scrollable(true)
                        .label("PDF này thuộc quyết định nào?");
                    choices
                        .iter()
                        .fold(menu, |menu, (id, label)| {
                            let id = *id;
                            menu.item(menu_action(&this, label.clone(), move |app, _, cx| {
                                app.start_draft(id, cx);
                            }))
                        })
                        .separator()
                        .item(PopupMenuItem::link(
                            "Thêm quyết định trên web…",
                            format!("{}/management/guidelines", *SERVER),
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
        let open = self.draft.as_ref().map(|draft| draft.revision_id);
        let menu = self
            .library
            .iter()
            .filter_map(|guideline| Some((guideline, guideline.draft?)))
            .filter(|(_, draft)| draft.status == RevisionStatus::Draft)
            .fold(SidebarMenu::new(), |menu, (guideline, draft)| {
                // The open draft is counted here, where changes show before the list is reloaded.
                let (approved, total) = if open == Some(draft.revision_id) {
                    self.review_progress()
                } else {
                    (draft.approved, draft.blocks)
                };
                let progress = format!("{approved}/{total}");
                menu.child(
                    SidebarMenuItem::new(guideline.document_number.clone())
                        .icon(Icon::new(IconName::Layers))
                        .active(open == Some(draft.revision_id))
                        .suffix(move |_, _| count_badge(progress.clone(), GRAPHITE, SECONDARY))
                        .on_click(cx.listener(move |this, _, window, cx| {
                            this.open_draft(draft.revision_id, window, cx);
                        })),
                )
            })
            .child(
                SidebarMenuItem::new("Tải lại")
                    .icon(Icon::new(IconName::RefreshCw))
                    .on_click(cx.listener(|this, _, _, cx| this.load_library(cx))),
            );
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
}
