//! The right-hand document pane.
//!
//! The Markdown tab is the review surface, modeled on the MinerU webui's
//! trace mode: the document reads as one continuous text, yet every block is
//! a target. Hovering a block outlines it here and on the PDF; clicking it
//! selects it, shows its page and opens its actions (edit, approve, skip).
//! Clicking a region on the PDF scrolls here, and with page sync on,
//! reading through the Markdown turns the PDF pages.

use std::path::Path;
use std::sync::Arc;

use gpui_kit::assets::IconName;
use gpui_kit::base::TextView;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::input::Textarea;
use gpui_kit::component::menu::DropdownMenu;
use gpui_kit::component::{Disableable, Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::chrome::menu_action;
use super::{DocTab, StudioApp, TraceRow};
use crate::drafts::{BlockChange, RevisionStatus, StitchMode};
use crate::models::{QaIssue, QaSeverity, ReviewBlock};
use crate::theme::{
    DANGER, GRAPHITE, INK, PAPER, RULE, SPARK, WARNING, WARNING_WASH, block_kind, hex, hex_a,
};
use crate::ui::{self, BadgeVariant};
use crate::worker::PageRegion;

/// Reading width of the Markdown column, close to the frontend's prose.
const PROSE_WIDTH: f32 = 760.;

/// The extractor sometimes takes a title for plain text, so any one-line block may be made a heading.
fn can_be_heading(block: &ReviewBlock) -> bool {
    block.heading_level().is_some()
        || (matches!(block.block_type.as_str(), "text" | "title" | "list")
            && !block.markdown.trim().is_empty()
            && !block.markdown.trim().contains('\n'))
}

/// Heading levels decide how the document is cut into sections for search, so they can be set
/// without opening the editor.
fn heading_level_menu(
    block: &ReviewBlock,
    saving: bool,
    cx: &mut Context<StudioApp>,
) -> impl IntoElement {
    let level = block.heading_level();
    let choices: Vec<(&'static str, String)> = [
        ("Cấp 1: bệnh hoặc kỹ thuật", Some(1)),
        ("Cấp 2: mục I, II, III", Some(2)),
        ("Cấp 3", Some(3)),
        ("Cấp 4", Some(4)),
        ("Không phải tiêu đề", None),
    ]
    .into_iter()
    .filter(|(_, choice)| *choice != level)
    .map(|(label, choice)| (label, block.with_heading_level(choice)))
    .collect();
    let id = block.id.clone();
    let this = cx.entity().downgrade();

    ui::small_button("heading-level")
        .ghost()
        .dropdown_caret(true)
        .label(level.map_or_else(|| "Văn bản".to_owned(), |level| format!("Cấp {level}")))
        .disabled(saving)
        .dropdown_menu(move |menu, _, _| {
            choices
                .iter()
                .fold(ui::menu(menu), |menu, (label, markdown)| {
                    let (id, markdown) = (id.clone(), markdown.clone());
                    menu.item(menu_action(&this, *label, move |app, _, cx| {
                        let change = BlockChange {
                            markdown: Some(markdown.clone()),
                            status: None,
                            stitch_mode: None,
                        };
                        app.change_block(&id, change, cx);
                    }))
                })
        })
}

/// Controls cross-page stitching with the preceding block while keeping original PDF bounding boxes.
fn stitch_mode_menu(
    block: &ReviewBlock,
    saving: bool,
    cx: &mut Context<StudioApp>,
) -> impl IntoElement {
    let current = StitchMode::from_opt(block.continues_previous);
    let choices = [StitchMode::Auto, StitchMode::Merge, StitchMode::Split];
    let id = block.id.clone();
    let this = cx.entity().downgrade();

    ui::small_button("stitch-mode")
        .ghost()
        .dropdown_caret(true)
        .label(current.label())
        .disabled(saving)
        .dropdown_menu(move |menu, _, _| {
            choices.into_iter().fold(ui::menu(menu), |menu, mode| {
                let id = id.clone();
                menu.item(menu_action(&this, mode.label(), move |app, _, cx| {
                    app.change_block(
                        &id,
                        BlockChange {
                            markdown: None,
                            status: None,
                            stitch_mode: Some(mode),
                        },
                        cx,
                    );
                }))
            })
        })
}

impl StudioApp {
    pub(super) fn render_document(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let issues = &self.doc.qa_issues;

        v_flex()
            .size_full()
            .bg(hex(PAPER))
            .border_l_1()
            .border_color(hex(RULE))
            .child(self.render_document_toolbar(issues.len(), cx))
            .children(self.render_draft_banners(cx))
            .child(match self.doc_tab {
                DocTab::Markdown => self.render_trace_tab(cx).into_any_element(),
                DocTab::Qa => render_qa_tab(issues).into_any_element(),
                DocTab::Outline => self.render_outline_tab(cx).into_any_element(),
                DocTab::Library => self.render_library_tab(cx).into_any_element(),
            })
    }

    fn render_draft_banners(&self, cx: &mut Context<Self>) -> Vec<AnyElement> {
        let mut banners = Vec::new();
        let Some(draft) = &self.doc.draft else {
            return banners;
        };
        if self.doc_tab == DocTab::Library {
            return banners;
        }

        if self.confirm_discard_draft && draft.status == RevisionStatus::Draft {
            banners.push(
                h_flex()
                    .w_full()
                    .px_4()
                    .py_2()
                    .gap_2()
                    .border_b_1()
                    .border_color(hex_a(DANGER, 0.35))
                    .bg(hex_a(DANGER, 0.08))
                    .text_xs()
                    .text_color(hex(DANGER))
                    .child(Icon::new(IconName::TriangleAlert).size(px(14.)))
                    .child(div().flex_1().child("Hủy bản nháp chung này? Mọi chỉnh sửa chưa duyệt trên bản nháp sẽ bị bỏ qua."))
                    .child(
                        ui::small_button("cancel-discard-draft")
                            .ghost()
                            .label("Giữ lại")
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.confirm_discard_draft = false;
                                cx.notify();
                            })),
                    )
                    .child(
                        ui::small_button("confirm-discard-draft")
                            .danger()
                            .label("Xác nhận hủy")
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.confirm_discard_draft = false;
                                this.discard_open_draft(cx);
                            })),
                    )
                    .into_any_element(),
            );
        }

        if let Some(note) = &draft.review_note {
            banners.push(
                h_flex()
                    .w_full()
                    .px_4()
                    .py_2()
                    .gap_2()
                    .border_b_1()
                    .border_color(hex_a(DANGER, 0.25))
                    .bg(hex_a(DANGER, 0.08))
                    .text_xs()
                    .text_color(hex(DANGER))
                    .child(Icon::new(IconName::TriangleAlert).size(px(14.)))
                    .child(
                        div()
                            .flex_1()
                            .child(format!("Yêu cầu sửa từ người duyệt: {note}")),
                    )
                    .into_any_element(),
            );
        }

        if draft.status == RevisionStatus::InReview {
            let rev_id = draft.revision_id;
            banners.push(
                h_flex()
                    .w_full()
                    .px_4()
                    .py_2()
                    .gap_2()
                    .border_b_1()
                    .border_color(hex_a(WARNING, 0.3))
                    .bg(hex(WARNING_WASH))
                    .text_xs()
                    .text_color(hex(INK))
                    .child(div().flex_1().child("Bản nháp đã gửi duyệt và đang khóa chỉnh sửa. Bấm Rút lại nếu cần sửa tiếp."))
                    .child(
                        ui::small_button("banner-withdraw")
                            .outline()
                            .label("Rút lại để sửa")
                            .on_click(cx.listener(move |this, _, _, cx| {
                                this.withdraw_draft(rev_id, cx);
                            })),
                    )
                    .into_any_element(),
            );
        } else if draft.status == RevisionStatus::Draft {
            let claim_summary = if draft.claims.is_empty() {
                "Workspace chung · Chưa có ai nhận cụm trang".to_owned()
            } else {
                let parts: Vec<String> = draft
                    .claims
                    .iter()
                    .map(|c| format!("{} (tr. {}–{})", c.user_name, c.first_page, c.last_page))
                    .collect();
                format!("Đang làm chung: {}", parts.join(" · "))
            };
            let current_page = self.doc.current_page.max(1);
            let max_page = self.doc.total_pages.max(current_page);
            let claim_end = (current_page + 9).min(max_page);
            banners.push(
                h_flex()
                    .w_full()
                    .px_4()
                    .py_1p5()
                    .gap_2()
                    .border_b_1()
                    .border_color(hex(RULE))
                    .bg(hex_a(INK, 0.02))
                    .text_xs()
                    .text_color(hex(GRAPHITE))
                    .child(div().flex_1().min_w_0().truncate().child(claim_summary))
                    .child(
                        ui::small_button("claim-range")
                            .ghost()
                            .label(format!("Nhận tr. {current_page}–{claim_end}"))
                            .on_click(cx.listener(|this, _, _, cx| this.claim_current_range(cx))),
                    )
                    .when(!draft.claims.is_empty(), |el| {
                        el.child(
                            ui::small_button("release-claim")
                                .ghost()
                                .label("Trả trang")
                                .on_click(cx.listener(|this, _, _, cx| this.release_my_claim(cx))),
                        )
                    })
                    .child(
                        ui::small_button("sync-workspace")
                            .ghost()
                            .icon(Icon::new(IconName::RefreshCw))
                            .label("Đồng bộ")
                            .on_click(
                                cx.listener(|this, _, _, cx| this.sync_shared_draft(false, cx)),
                            ),
                    )
                    .into_any_element(),
            );
        }

        banners
    }

    fn is_read_only_draft(&self) -> bool {
        self.doc
            .draft
            .as_ref()
            .is_some_and(|d| d.status != RevisionStatus::Draft)
    }

    /// The view's name and sync/save status on the left; its actions on the right.
    fn render_document_toolbar(
        &self,
        issue_count: usize,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let has_blocks = !self.doc.blocks.is_empty();
        let read_only = self.is_read_only_draft();
        let unsent = self.unsent_blocks();
        let (approved, total) = self.review_progress();
        let (title, detail, status_color) = match self.doc_tab {
            DocTab::Markdown if has_blocks => {
                let (status_text, color) = if !self.doc.saving_blocks.is_empty() || self.sending {
                    ("● Đang lưu lên máy chủ…".to_owned(), WARNING)
                } else if let Some(draft) = &self.doc.draft {
                    if draft.status != RevisionStatus::Draft {
                        (
                            format!(
                                "{} · Chỉ đọc (đang chờ duyệt trên Web)",
                                draft.document_number
                            ),
                            WARNING,
                        )
                    } else if unsent > 0 {
                        (
                            format!(
                                "{} · Còn {unsent} khối mới chưa tải lên",
                                draft.document_number
                            ),
                            WARNING,
                        )
                    } else {
                        (
                            format!(
                                "{} · ● Đã lưu tự động · {approved}/{total} đã duyệt",
                                draft.document_number
                            ),
                            SPARK,
                        )
                    }
                } else {
                    (
                        format!(
                            "○ Bản cục bộ ({} khối · {} trang) · Bấm Tải lên để lưu & làm chung",
                            self.doc.blocks.len(),
                            self.page_count()
                        ),
                        GRAPHITE,
                    )
                };
                ("Markdown", status_text, color)
            }
            DocTab::Markdown => ("Markdown", "Bản xem trước".to_owned(), GRAPHITE),
            DocTab::Qa => ("Kiểm tra OCR", format!("{issue_count} cảnh báo"), GRAPHITE),
            DocTab::Outline => (
                "Mục lục & Chunks",
                self.doc.draft.as_ref().map_or_else(
                    || "Chưa gắn quyết định".to_owned(),
                    |d| d.document_number.clone(),
                ),
                GRAPHITE,
            ),
            DocTab::Library => (
                "Thư viện",
                format!("{} quyết định", self.library.len()),
                GRAPHITE,
            ),
        };
        let reviewing = has_blocks && self.doc_tab == DocTab::Markdown && !read_only;

        ui::toolbar("document-toolbar")
            .content(
                div()
                    .pl_1()
                    .flex_shrink_0()
                    .text_sm()
                    .font_weight(FontWeight::SEMIBOLD)
                    .child(title),
            )
            // The detail gives way first, so the buttons are never pushed out of sight.
            .content(
                div()
                    .flex_1()
                    .min_w_0()
                    .truncate()
                    .text_xs()
                    .text_color(hex(status_color))
                    .child(detail),
            )
            .when(reviewing, |el| {
                el.content(
                    ui::button("approve-page")
                        .ghost()
                        .icon(Icon::new(IconName::CheckCheck))
                        .label(format!("Duyệt trang {}", self.doc.current_page))
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.approve_current_page(cx);
                        })),
                )
            })
            .content(self.render_more_menu(cx))
            .when_some(self.render_send_button(cx), |el, send| el.content(send))
    }

    /// Rarer actions, out of the way.
    fn render_more_menu(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let this = cx.entity().downgrade();
        let page = self.doc.current_page;
        let can_reparse = !self.parsing && self.doc.pdf_path.is_some();
        let is_draft = self
            .doc
            .draft
            .as_ref()
            .is_some_and(|d| d.status == RevisionStatus::Draft);
        let is_blank = self
            .doc
            .draft
            .as_ref()
            .is_some_and(|d| d.blank_pages.contains(&page));
        let blank_label = if is_blank {
            format!("Bỏ đánh dấu trang trắng (trang {page})")
        } else {
            format!("Đánh dấu trang {page} là trang trắng")
        };

        ui::icon_button("more-menu", IconName::Ellipsis)
            .ghost()
            .tooltip("Thao tác khác")
            .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                ui::menu(menu)
                    .min_w(px(300.))
                    .item(
                        menu_action(
                            &this,
                            "Lưu Markdown vào máy (Ctrl+S)",
                            |app, window, cx| {
                                app.save_markdown(window, cx);
                            },
                        )
                        .icon(Icon::new(IconName::FileDown)),
                    )
                    .item(
                        menu_action(
                            &this,
                            format!("Trích xuất lại trang {page} (nắn trang lệch, ảnh nét hơn)"),
                            |app, window, cx| app.request_reparse_page(window, cx),
                        )
                        .icon(Icon::new(IconName::Sparkles))
                        .disabled(!can_reparse),
                    )
                    .when(is_draft, |m| {
                        m.separator()
                            .item(
                                menu_action(&this, blank_label.clone(), move |app, _, cx| {
                                    app.toggle_blank_page(page, cx);
                                })
                                .icon(Icon::new(IconName::FileMinus)),
                            )
                            .item(
                                menu_action(
                                    &this,
                                    "Hủy bản nháp chung này…",
                                    |app, _, cx| {
                                        app.confirm_discard_draft = true;
                                        cx.notify();
                                    },
                                )
                                .icon(Icon::new(IconName::Trash)),
                            )
                    })
            })
    }

    fn render_trace_tab(&self, cx: &mut Context<Self>) -> impl IntoElement {
        if self.doc.blocks.is_empty() {
            let hint = if let Some(draft) = &self.doc.draft {
                format!(
                    "Bản nháp chung {} đã sẵn sàng trên máy chủ ({} trang). Bấm Trích xuất ở khung PDF bên trái để chia khối — các trang vừa trích xuất sẽ tự động lưu lên bản nháp chung cho cả nhóm cùng làm.",
                    draft.document_number, self.doc.total_pages
                )
            } else {
                "Bấm Trích xuất bằng PaddleOCR-VL 1.8 để chia tài liệu thành từng khối và \
                 duyệt chúng ngay trên Markdown."
                    .to_owned()
            };
            return v_flex()
                .flex_1()
                .min_h_0()
                .child(div().flex_shrink_0().px_6().pt_5().child(ui::alert(
                    "extract-hint",
                    hint,
                    IconName::Layers,
                    false,
                )))
                .child(div().flex_1().min_h_0().px_6().py_4().child(
                    ui::markdown("plain-markdown", self.doc.markdown.clone()).scrollable(true),
                ))
                .into_any_element();
        }

        v_flex()
            .flex_1()
            .min_h_0()
            .child(
                list(
                    self.trace_list.clone(),
                    cx.processor(|this, ix, _window, cx| {
                        let row = this.doc.trace_rows[ix];
                        let item = match row {
                            TraceRow::Page(page) => {
                                this.render_page_divider(page, cx).into_any_element()
                            }
                            TraceRow::Block(block_ix) => this
                                .render_trace_block(&this.doc.blocks[block_ix], cx)
                                .into_any_element(),
                        };
                        div()
                            .w_full()
                            .flex()
                            .justify_center()
                            .px_10()
                            .when(ix == 0, |d| d.pt_4())
                            .when(ix + 1 == this.doc.trace_rows.len(), |d| d.pb_24())
                            .child(item)
                            .into_any_element()
                    }),
                )
                .size_full(),
            )
            .into_any_element()
    }

    fn render_page_divider(&self, page: u32, cx: &mut Context<Self>) -> impl IntoElement {
        let current = page == self.doc.current_page;
        h_flex()
            .id(SharedString::from(format!("trace-page-{page}")))
            .w_full()
            .max_w(px(PROSE_WIDTH))
            .pt_5()
            .pb_2()
            .gap_3()
            .cursor_pointer()
            .child(div().flex_1().h(px(1.)).bg(hex(RULE)))
            .child(ui::badge(
                format!("Trang {page}"),
                if current {
                    BadgeVariant::Accent
                } else {
                    BadgeVariant::Secondary
                },
            ))
            .child(div().flex_1().h(px(1.)).bg(hex(RULE)))
            .on_click(cx.listener(move |this, _, _, cx| {
                if page != this.doc.current_page {
                    this.request_render_page(page, cx);
                }
            }))
    }

    fn render_trace_block(&self, block: &ReviewBlock, cx: &mut Context<Self>) -> impl IntoElement {
        let kind = block_kind(&block.block_type);
        let selected = self.doc.selected_block_id.as_deref() == Some(block.id.as_str());
        let hovered = self.doc.hovered_block_id.as_deref() == Some(block.id.as_str());
        let editing = self.doc.editing_block_id.as_deref() == Some(block.id.as_str());
        let issues: &[QaIssue] = if block.excluded {
            &[]
        } else {
            self.doc
                .block_qa_issues
                .get(&block.id)
                .map(Vec::as_slice)
                .unwrap_or(&[])
        };
        let strong = kind.strong();
        let id_click = block.id.clone();
        let id_hover = block.id.clone();

        div()
            .id(SharedString::from(format!("trace-{}", block.id)))
            .relative()
            .w_full()
            .max_w(px(PROSE_WIDTH))
            .my(px(2.))
            .px_4()
            .py_2()
            .rounded(px(6.))
            .border_1()
            .border_color(transparent_black())
            .cursor_pointer()
            .when(!selected, |el| {
                el.hover(|s| s.border_color(strong).bg(kind.wash(0.05)))
            })
            .when(hovered && !selected, |el| {
                el.border_color(strong).bg(kind.wash(0.05))
            })
            .when(selected, |el| {
                el.border_2()
                    .px(px(15.))
                    .py(px(7.))
                    .border_color(strong)
                    .bg(kind.wash(0.08))
            })
            .on_hover(cx.listener(move |this, hovered: &bool, _, cx| {
                this.set_hovered_block(&id_hover, *hovered, cx);
            }))
            .when(!editing, |el| {
                el.on_click(cx.listener(move |this, _, _, cx| {
                    this.select_block(id_click.clone(), false, cx);
                }))
            })
            // Gutter marks outside the reading column: reviewed, or a QA warning.
            .when(block.reviewed && !block.excluded, |el| {
                el.child(
                    div()
                        .absolute()
                        .left(px(-26.))
                        .top(px(10.))
                        .text_color(hex(SPARK))
                        .child(Icon::new(IconName::CircleCheck).size(px(16.))),
                )
            })
            .when(!issues.is_empty() && !block.reviewed, |el| {
                el.child(
                    div()
                        .absolute()
                        .left(px(-26.))
                        .top(px(10.))
                        .text_color(hex(WARNING))
                        .child(Icon::new(IconName::TriangleAlert).size(px(16.))),
                )
            })
            .when(selected, |el| {
                el.child(self.render_block_actions(block, issues, editing, cx))
            })
            .child(
                div()
                    .when(block.excluded && !editing, |d| d.opacity(0.4))
                    .child(block_body(
                        block,
                        self.doc.pdf_path.as_deref(),
                        editing,
                        self.doc.conflicted_block_id.as_ref() == Some(&block.id),
                        &self.block_editor,
                    )),
            )
    }

    fn render_block_actions(
        &self,
        block: &ReviewBlock,
        issues: &[QaIssue],
        editing: bool,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let kind = block_kind(&block.block_type);
        let saving = self.doc.saving_blocks.contains(&block.id);
        let read_only = self.is_read_only_draft();
        let id_edit = block.id.clone();
        let id_review = block.id.clone();
        let id_exclude = block.id.clone();

        h_flex()
            .mb_2()
            .pb_2()
            .gap_2()
            .border_b_1()
            .border_color(hex_a(INK, 0.08))
            .child(
                h_flex()
                    .flex_1()
                    .min_w_0()
                    .gap_2()
                    .text_xs()
                    .child(
                        div()
                            .px_1p5()
                            .py(px(1.))
                            .rounded(px(4.))
                            .bg(kind.wash(0.14))
                            .text_color(kind.strong())
                            .font_weight(FontWeight::SEMIBOLD)
                            .child(kind.label),
                    )
                    .child(div().text_color(hex(GRAPHITE)).child(format!(
                        "#{} · Trang {}",
                        block.index + 1,
                        block.page
                    )))
                    .when(block.excluded, |el| {
                        el.child(div().text_color(hex(GRAPHITE)).child("· Đã bỏ qua"))
                    })
                    .when(block.continues_previous == Some(true), |el| {
                        el.child(div().text_color(hex(SPARK)).child("· ↳ Nối khối trước"))
                    })
                    .when(block.continues_previous == Some(false), |el| {
                        el.child(div().text_color(hex(GRAPHITE)).child("· ⊘ Tách riêng"))
                    })
                    .when_some(issues.first(), |el, issue| {
                        el.child(
                            h_flex()
                                .min_w_0()
                                .gap_1()
                                .px_1p5()
                                .py(px(1.))
                                .rounded(px(4.))
                                .bg(hex(WARNING_WASH))
                                .text_color(hex(WARNING))
                                .child(Icon::new(IconName::TriangleAlert).size(px(12.)))
                                .child(div().truncate().child(issue.title.clone())),
                        )
                    }),
            )
            .when(editing, |el| {
                el.child(
                    ui::small_button("cancel-edit")
                        .ghost()
                        .label("Hủy")
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.request_cancel_edit(window, cx);
                        })),
                )
                .child(
                    ui::small_button("save-edit")
                        .primary()
                        .icon(Icon::new(IconName::Check))
                        .label(if saving {
                            "Đang lưu…"
                        } else {
                            "Lưu khối"
                        })
                        .disabled(saving)
                        .on_click(cx.listener(|this, _, _, cx| {
                            this.commit_editing_block(cx);
                        })),
                )
            })
            .when(!editing && read_only, |el| {
                el.child(ui::badge("Chỉ đọc", BadgeVariant::Secondary))
            })
            .when(!editing && !read_only, |el| {
                el.when(can_be_heading(block), |el| {
                    el.child(heading_level_menu(block, saving, cx))
                })
                .child(stitch_mode_menu(block, saving, cx))
                .child(
                    ui::small_button("edit-block")
                        .ghost()
                        .icon(Icon::new(IconName::Pencil))
                        .label("Sửa")
                        .on_click(cx.listener(move |this, _, window, cx| {
                            let id = id_edit.clone();
                            this.leave_editor(window, cx, move |app, window, cx| {
                                app.start_editing_block(id.clone(), window, cx);
                            });
                        })),
                )
                .when(!block.excluded, |el| {
                    el.child(
                        ui::small_button("review-block")
                            .when(block.reviewed, |b| b.success())
                            .when(!block.reviewed, |b| b.outline())
                            .icon(Icon::new(IconName::Check))
                            .label(if block.reviewed {
                                "Đã duyệt"
                            } else {
                                "Duyệt"
                            })
                            .on_click(cx.listener(move |this, _, _, cx| {
                                this.toggle_block_reviewed(&id_review, cx);
                            })),
                    )
                })
                .child(
                    ui::small_button("exclude-block")
                        .ghost()
                        .icon(Icon::new(if block.excluded {
                            IconName::RotateCcw
                        } else {
                            IconName::Ban
                        }))
                        .label(if block.excluded {
                            "Khôi phục"
                        } else {
                            "Bỏ qua"
                        })
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.toggle_block_excluded(&id_exclude, cx);
                        })),
                )
            })
    }
}

/// Image blocks link to their picture as `ocr://page-13/block-9` (`mineru://` in older drafts),
/// which only names the block: the picture itself is cut out of the PDF page.
struct RegionImage;

impl Asset for RegionImage {
    type Source = PageRegion;
    type Output = Result<Arc<RenderImage>, ImageCacheError>;

    fn load(
        region: PageRegion,
        cx: &mut App,
    ) -> impl Future<Output = Self::Output> + Send + 'static {
        // Reads the file only once polled, after it has been rendered.
        let image = ImgResourceLoader::load(Resource::Path(region.image_path().into()), cx);
        async move {
            region
                .render()
                .map_err(|err| ImageCacheError::Asset(err.into()))?;
            image.await
        }
    }
}

fn block_markdown(id: String, block: &ReviewBlock, pdf: Option<&Path>) -> TextView {
    let region = pdf.map(|pdf| PageRegion::new(pdf, block.page, block.bbox));
    ui::markdown(SharedString::from(id), block.markdown.clone()).image_source(move |uri| {
        match &region {
            Some(region) if uri.starts_with("ocr://") || uri.starts_with("mineru://") => {
                let region = region.clone();
                ImageSource::from(move |window: &mut Window, cx: &mut App| {
                    window.use_asset::<RegionImage>(&region, cx)
                })
            }
            _ => ImageSource::from(uri.clone()),
        }
    })
}

fn block_body(
    block: &ReviewBlock,
    pdf: Option<&Path>,
    editing: bool,
    conflicted: bool,
    editor: &Entity<gpui_kit::component::input::TextareaState>,
) -> AnyElement {
    if editing {
        v_flex()
            .gap_3()
            .child(
                div()
                    .h(px(200.))
                    .child(ui::filled(Textarea::new(editor).h_full()).line_height(relative(1.7))),
            )
            .when(conflicted, |el| {
                el.child(
                    div()
                        .text_xs()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(hex(WARNING))
                        .child("Bản hiện tại, do người khác vừa lưu:"),
                )
                .child(block_markdown(format!("current-{}", block.id), block, pdf))
            })
            .into_any_element()
    } else if block.markdown.trim().is_empty() {
        div()
            .text_sm()
            .italic()
            .text_color(hex(GRAPHITE))
            .child("(Khối rỗng)")
            .into_any_element()
    } else {
        // A picture alone keeps the share of the width it has on the page.
        let markdown = block.markdown.trim();
        let picture_only = markdown.starts_with("![") && !markdown.contains('\n');
        let [x1, _, x2, _] = block.bbox;
        div()
            .when(picture_only, |el| el.max_w(px(PROSE_WIDTH * (x2 - x1))))
            .child(block_markdown(format!("md-{}", block.id), block, pdf))
            .into_any_element()
    }
}

fn render_qa_tab(issues: &[QaIssue]) -> impl IntoElement {
    if issues.is_empty() {
        return ui::empty(
            IconName::CircleCheck,
            "Không có cảnh báo",
            "Không thấy chữ `ư` bị đọc thành `ƣ`, ký hiệu độ `°` bị mất, hay bảng bị gộp ô.",
        )
        .into_any_element();
    }

    v_flex()
        .id("qa-scroll")
        .flex_1()
        .min_h_0()
        .overflow_y_scroll()
        .p_4()
        .gap_2()
        .children(issues.iter().enumerate().map(|(ix, issue)| {
            ui::alert(
                ("qa-issue", ix),
                issue.snippet.clone(),
                IconName::TriangleAlert,
                issue.severity == QaSeverity::High,
            )
            .title(format!("{} · Dòng {}", issue.title, issue.line))
            .flex_shrink_0()
        }))
        .into_any_element()
}
