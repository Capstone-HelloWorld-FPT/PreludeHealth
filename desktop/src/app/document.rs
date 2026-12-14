//! The right-hand document pane.
//!
//! The Markdown tab is the review surface, modeled on the MinerU webui's
//! trace mode: the document reads as one continuous text, yet every block is
//! a target. Hovering a block outlines it here and on the PDF; clicking it
//! selects it, shows its page and opens its actions (edit, approve, skip).
//! Clicking a region on the PDF scrolls here, and with page sync on,
//! reading through the Markdown turns the PDF pages.

use gpui_kit::assets::IconName;
use gpui_kit::base::TextView;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::input::Textarea;
use gpui_kit::component::menu::DropdownMenu;
use gpui_kit::component::{Disableable, Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::chrome::{button, icon_only_button, menu_action, small_button, toolbar};
use super::{DocTab, ReviewScope, StudioApp, TraceRow};
use crate::drafts::BlockChange;
use crate::models::{QaIssue, QaSeverity, ReviewBlock};
use crate::qa::run_clinical_qa;
use crate::theme::{
    CITE, CITE_WASH, DANGER, DANGER_WASH, GRAPHITE, INK, PAPER, RULE, SECONDARY, SIDEBAR, SPARK,
    SPARK_WASH, WARNING, WARNING_WASH, block_kind, hex, hex_a,
};

/// Reading width of the Markdown column, close to the frontend's prose.
const PROSE_WIDTH: f32 = 760.;

/// MinerU sometimes takes a title for plain text, so any one-line block may be made a heading.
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

    small_button("heading-level")
        .ghost()
        .dropdown_caret(true)
        .label(level.map_or_else(|| "Văn bản".to_owned(), |level| format!("Cấp {level}")))
        .disabled(saving)
        .dropdown_menu(move |menu, _, _| {
            choices.iter().fold(menu, |menu, (label, markdown)| {
                let (id, markdown) = (id.clone(), markdown.clone());
                menu.item(menu_action(&this, *label, move |app, window, cx| {
                    let change = BlockChange {
                        markdown: Some(markdown.clone()),
                        status: None,
                    };
                    app.change_block(&id, change, window, cx);
                }))
            })
        })
}

impl StudioApp {
    pub(super) fn render_document(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let issues = run_clinical_qa(&self.markdown);

        v_flex()
            .size_full()
            .bg(hex(PAPER))
            .border_l_1()
            .border_color(hex(RULE))
            .child(self.render_document_toolbar(issues.len(), cx))
            .child(match self.doc_tab {
                DocTab::Markdown => self.render_trace_tab(cx).into_any_element(),
                DocTab::Blocks => self.render_blocks_tab(cx).into_any_element(),
                DocTab::Source => self.render_source_tab().into_any_element(),
                DocTab::Qa => render_qa_tab(&issues).into_any_element(),
            })
    }

    /// The view's name and size on the left; its actions and export on the right.
    fn render_document_toolbar(
        &self,
        issue_count: usize,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let has_blocks = !self.blocks.is_empty();
        let (title, detail) = match self.doc_tab {
            DocTab::Markdown if has_blocks => (
                "Markdown",
                match &self.draft {
                    Some(draft) => {
                        format!("{} · {} khối", draft.document_number, self.blocks.len())
                    }
                    None => format!("{} khối · {} trang", self.blocks.len(), self.page_count()),
                },
            ),
            DocTab::Markdown => ("Markdown", "Bản xem trước".to_owned()),
            DocTab::Blocks => ("Khối", String::new()),
            DocTab::Qa => ("Kiểm tra", format!("{issue_count} cảnh báo")),
            DocTab::Source => (
                "Mã nguồn",
                format!("{} dòng", self.markdown.lines().count()),
            ),
        };
        let reviewing = has_blocks && matches!(self.doc_tab, DocTab::Markdown | DocTab::Blocks);

        toolbar()
            .child(
                div()
                    .pl_1()
                    .text_sm()
                    .font_weight(FontWeight::SEMIBOLD)
                    .child(title),
            )
            .when(!detail.is_empty(), |el| {
                el.child(div().text_xs().text_color(hex(GRAPHITE)).child(detail))
            })
            .when(self.doc_tab == DocTab::Blocks && has_blocks, |el| {
                el.child(self.render_scope_switch(cx))
            })
            .child(div().flex_1())
            .when(self.doc_tab == DocTab::Source, |el| {
                el.child(
                    button("apply-full-md")
                        .outline()
                        .icon(Icon::new(IconName::Check))
                        .label("Áp dụng")
                        .tooltip("Thay Markdown bằng nội dung đã sửa ở đây")
                        .on_click(cx.listener(|this, _, _, cx| this.apply_full_editor(cx))),
                )
            })
            .when(reviewing, |el| {
                el.child(
                    button("approve-page")
                        .ghost()
                        .icon(Icon::new(IconName::CheckCheck))
                        .label(format!("Duyệt trang {}", self.current_page))
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.approve_current_page(window, cx);
                        })),
                )
                .child(self.render_more_menu(cx))
            })
            .child(
                button("save-md")
                    .outline()
                    .icon(Icon::new(IconName::FileDown))
                    .label("Lưu Markdown")
                    .on_click(cx.listener(|this, _, _, cx| this.save_markdown(cx))),
            )
            .children(self.render_send_button(cx))
    }

    /// Rarer page actions, out of the way.
    fn render_more_menu(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let this = cx.entity().downgrade();
        let page = self.current_page;
        let can_reparse = !self.parsing && self.pdf_path.is_some();

        icon_only_button("more-menu", IconName::Ellipsis)
            .ghost()
            .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                menu.min_w(px(260.)).item(
                    menu_action(
                        &this,
                        format!("Phân tích lại trang {page} bằng Advanced"),
                        |app, window, cx| app.reparse_current_page_advanced(window, cx),
                    )
                    .icon(Icon::new(IconName::Sparkles))
                    .disabled(!can_reparse),
                )
            })
    }

    fn render_scope_switch(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let page_count = self
            .blocks
            .iter()
            .filter(|b| b.page == self.current_page)
            .count();
        let scopes = [
            (
                ReviewScope::CurrentPage,
                format!("Trang {} ({page_count})", self.current_page),
            ),
            (
                ReviewScope::AllPages,
                format!("Tất cả ({})", self.blocks.len()),
            ),
        ];

        h_flex()
            .ml_2()
            .p(px(2.))
            .gap(px(2.))
            .rounded(px(6.))
            .bg(hex(SECONDARY))
            .children(scopes.into_iter().map(|(scope, label)| {
                let active = self.review_scope == scope;
                div()
                    .id(SharedString::from(format!("scope-{scope:?}")))
                    .px_2p5()
                    .h(px(24.))
                    .flex()
                    .items_center()
                    .rounded(px(4.))
                    .text_xs()
                    .cursor_pointer()
                    .when(active, |d| {
                        d.bg(hex(PAPER)).shadow_xs().font_weight(FontWeight::MEDIUM)
                    })
                    .when(!active, |d| d.text_color(hex(GRAPHITE)))
                    .child(label)
                    .on_click(cx.listener(move |this, _, _, cx| {
                        this.review_scope = scope;
                        cx.notify();
                    }))
            }))
    }

    fn render_trace_tab(&self, cx: &mut Context<Self>) -> impl IntoElement {
        if self.blocks.is_empty() {
            return v_flex()
                .flex_1()
                .min_h_0()
                .child(
                    h_flex()
                        .flex_shrink_0()
                        .mx_6()
                        .mt_5()
                        .px_4()
                        .py_3()
                        .gap_3()
                        .rounded(px(8.))
                        .bg(hex(CITE_WASH))
                        .text_sm()
                        .text_color(hex(INK))
                        .child(
                            div()
                                .text_color(hex(CITE))
                                .child(Icon::new(IconName::Layers).size(px(16.))),
                        )
                        .child(div().flex_1().min_w_0().child(
                            "Bấm Trích xuất bằng MinerU để chia tài liệu thành từng khối và \
                             duyệt chúng ngay trên Markdown.",
                        )),
                )
                .child(div().flex_1().min_h_0().px_6().py_4().child(
                    TextView::markdown("plain-markdown", self.markdown.clone()).scrollable(true),
                ))
                .into_any_element();
        }

        let rows = self.trace_rows();

        v_flex()
            .flex_1()
            .min_h_0()
            .child(
                v_flex()
                    .id("trace-scroll")
                    .flex_1()
                    .min_h_0()
                    .overflow_y_scroll()
                    .track_scroll(&self.trace_scroll)
                    .items_center()
                    .px_10()
                    .pt_4()
                    .pb_24()
                    .on_scroll(cx.listener(|_, _, window, cx| {
                        // The scroll offset settles during this frame; read it on the next.
                        cx.on_next_frame(window, |this, window, cx| {
                            this.sync_pdf_to_markdown(window, cx);
                        });
                    }))
                    .children(rows.into_iter().map(|row| {
                        match row {
                            TraceRow::Page(page) => {
                                self.render_page_divider(page, cx).into_any_element()
                            }
                            TraceRow::Block(ix) => self
                                .render_trace_block(&self.blocks[ix], cx)
                                .into_any_element(),
                        }
                    })),
            )
            .into_any_element()
    }

    fn render_page_divider(&self, page: u32, cx: &mut Context<Self>) -> impl IntoElement {
        let current = page == self.current_page;
        h_flex()
            .id(SharedString::from(format!("trace-page-{page}")))
            .w_full()
            .max_w(px(PROSE_WIDTH))
            .pt_5()
            .pb_2()
            .gap_3()
            .cursor_pointer()
            .child(div().flex_1().h(px(1.)).bg(hex(RULE)))
            .child(
                div()
                    .px_2p5()
                    .py(px(2.))
                    .rounded_full()
                    .text_xs()
                    .font_weight(FontWeight::MEDIUM)
                    .when(current, |d| d.bg(hex(CITE_WASH)).text_color(hex(CITE)))
                    .when(!current, |d| d.bg(hex(SECONDARY)).text_color(hex(GRAPHITE)))
                    .child(format!("Trang {page}")),
            )
            .child(div().flex_1().h(px(1.)).bg(hex(RULE)))
            .on_click(cx.listener(move |this, _, _, cx| {
                if page != this.current_page {
                    this.request_render_page(page, cx);
                }
            }))
    }

    fn render_trace_block(&self, block: &ReviewBlock, cx: &mut Context<Self>) -> impl IntoElement {
        let kind = block_kind(&block.block_type);
        let selected = self.selected_block_id.as_deref() == Some(block.id.as_str());
        let hovered = self.hovered_block_id.as_deref() == Some(block.id.as_str());
        let editing = self.editing_block_id.as_deref() == Some(block.id.as_str());
        let issues = if block.excluded {
            Vec::new()
        } else {
            run_clinical_qa(&block.markdown)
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
                el.on_click(cx.listener(move |this, _, window, cx| {
                    this.select_block(id_click.clone(), false, window, cx);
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
                el.child(self.render_block_actions(block, &issues, editing, cx))
            })
            .child(
                div()
                    .when(block.excluded && !editing, |d| d.opacity(0.4))
                    .child(block_body(
                        block,
                        editing,
                        self.conflicted_block_id.as_ref() == Some(&block.id),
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
        let saving = self.saving_blocks.contains(&block.id);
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
                    small_button("cancel-edit")
                        .ghost()
                        .label("Hủy")
                        .on_click(cx.listener(|this, _, _, cx| this.cancel_editing_block(cx))),
                )
                .child(
                    small_button("save-edit")
                        .primary()
                        .icon(Icon::new(IconName::Check))
                        .label(if saving {
                            "Đang lưu…"
                        } else {
                            "Lưu khối"
                        })
                        .disabled(saving)
                        .on_click(cx.listener(|this, _, window, cx| {
                            this.commit_editing_block(window, cx);
                        })),
                )
            })
            .when(!editing, |el| {
                el.when(can_be_heading(block), |el| {
                    el.child(heading_level_menu(block, saving, cx))
                })
                .child(
                    small_button("edit-block")
                        .ghost()
                        .icon(Icon::new(IconName::Pencil))
                        .label("Sửa")
                        .on_click(cx.listener(move |this, _, window, cx| {
                            this.start_editing_block(id_edit.clone(), window, cx);
                        })),
                )
                .when(!block.excluded, |el| {
                    el.child(
                        small_button("review-block")
                            .when(block.reviewed, |b| b.success())
                            .when(!block.reviewed, |b| b.outline())
                            .icon(Icon::new(IconName::Check))
                            .label(if block.reviewed {
                                "Đã duyệt"
                            } else {
                                "Duyệt"
                            })
                            .on_click(cx.listener(move |this, _, window, cx| {
                                this.toggle_block_reviewed(&id_review, window, cx);
                            })),
                    )
                })
                .child(
                    small_button("exclude-block")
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
                        .on_click(cx.listener(move |this, _, window, cx| {
                            this.toggle_block_excluded(&id_exclude, window, cx);
                        })),
                )
            })
    }

    fn render_blocks_tab(&self, cx: &mut Context<Self>) -> impl IntoElement {
        if self.blocks.is_empty() {
            return empty_state(
                IconName::ListChecks,
                "Chưa có khối nào",
                "Trích xuất bằng MinerU để xem danh sách khối theo trang.",
            )
            .into_any_element();
        }

        v_flex()
            .flex_1()
            .min_h_0()
            .child(
                v_flex()
                    .id("blocks-scroll")
                    .flex_1()
                    .min_h_0()
                    .overflow_y_scroll()
                    .track_scroll(&self.blocks_scroll)
                    .p_4()
                    .gap_3()
                    .children(
                        self.visible_list_blocks()
                            .into_iter()
                            .map(|block| self.render_block_card(block, cx)),
                    ),
            )
            .into_any_element()
    }

    fn render_block_card(
        &self,
        block: &ReviewBlock,
        cx: &mut Context<Self>,
    ) -> impl IntoElement + use<> {
        let kind = block_kind(&block.block_type);
        let selected = self.selected_block_id.as_deref() == Some(block.id.as_str());
        let editing = self.editing_block_id.as_deref() == Some(block.id.as_str());
        let issues = if block.excluded {
            Vec::new()
        } else {
            run_clinical_qa(&block.markdown)
        };
        let id_select = block.id.clone();
        let id_hover = block.id.clone();

        v_flex()
            .id(SharedString::from(format!("card-{}", block.id)))
            .flex_shrink_0()
            .rounded(px(8.))
            .border_1()
            .bg(hex(PAPER))
            .border_color(hex(RULE))
            .when(block.reviewed && !block.excluded, |d| {
                d.bg(hex(SPARK_WASH)).border_color(hex_a(SPARK, 0.35))
            })
            .when(block.excluded, |d| d.bg(hex(SIDEBAR)))
            .when(selected, |d| d.border_2().border_color(kind.strong()))
            .on_hover(cx.listener(move |this, hovered: &bool, _, cx| {
                this.set_hovered_block(&id_hover, *hovered, cx);
            }))
            .on_click(cx.listener(move |this, _, window, cx| {
                this.select_block(id_select.clone(), false, window, cx);
            }))
            .child(
                h_flex()
                    .px_3()
                    .py_2()
                    .gap_2()
                    .border_b_1()
                    .border_color(hex_a(INK, 0.06))
                    .child(div().size(px(8.)).rounded(px(2.)).bg(if block.excluded {
                        hex(0x94a3b8)
                    } else {
                        kind.strong()
                    }))
                    .child(
                        div()
                            .text_xs()
                            .font_weight(FontWeight::MEDIUM)
                            .child(kind.label),
                    )
                    .child(
                        div()
                            .flex_1()
                            .text_xs()
                            .text_color(hex(GRAPHITE))
                            .child(format!("#{} · Trang {}", block.index + 1, block.page)),
                    )
                    .when(block.reviewed && !block.excluded, |el| {
                        el.child(
                            h_flex()
                                .gap_1()
                                .text_xs()
                                .text_color(hex(SPARK))
                                .child(Icon::new(IconName::CircleCheck).size(px(13.)))
                                .child("Đã duyệt"),
                        )
                    })
                    .when(!issues.is_empty(), |el| {
                        el.child(
                            div()
                                .text_color(hex(WARNING))
                                .child(Icon::new(IconName::TriangleAlert).size(px(14.))),
                        )
                    }),
            )
            .when(selected, |el| {
                el.child(
                    div()
                        .px_3()
                        .pt_2()
                        .child(self.render_block_actions(block, &issues, editing, cx)),
                )
            })
            .child(
                div()
                    .px_3()
                    .py_2p5()
                    .when(block.excluded && !editing, |d| d.opacity(0.4))
                    .child(block_body(
                        block,
                        editing,
                        self.conflicted_block_id.as_ref() == Some(&block.id),
                        &self.block_editor,
                    )),
            )
    }

    fn render_source_tab(&self) -> impl IntoElement {
        div()
            .flex_1()
            .min_h_0()
            .p_4()
            .child(Textarea::new(&self.full_editor).h_full())
    }
}

fn block_body(
    block: &ReviewBlock,
    editing: bool,
    conflicted: bool,
    editor: &Entity<gpui_kit::component::input::TextareaState>,
) -> AnyElement {
    if editing {
        v_flex()
            .gap_3()
            .child(div().h(px(200.)).child(Textarea::new(editor).h_full()))
            .when(conflicted, |el| {
                el.child(
                    div()
                        .text_xs()
                        .font_weight(FontWeight::SEMIBOLD)
                        .text_color(hex(WARNING))
                        .child("Bản hiện tại, do người khác vừa lưu:"),
                )
                .child(TextView::markdown(
                    SharedString::from(format!("current-{}", block.id)),
                    block.markdown.clone(),
                ))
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
        TextView::markdown(
            SharedString::from(format!("md-{}", block.id)),
            block.markdown.clone(),
        )
        .into_any_element()
    }
}

fn empty_state(icon: IconName, title: &'static str, body: &'static str) -> impl IntoElement {
    v_flex()
        .flex_1()
        .items_center()
        .justify_center()
        .gap_2()
        .p_8()
        .child(
            div()
                .mb_1()
                .size(px(44.))
                .flex()
                .items_center()
                .justify_center()
                .rounded_full()
                .bg(hex(SECONDARY))
                .text_color(hex(GRAPHITE))
                .child(Icon::new(icon).size(px(20.))),
        )
        .child(div().font_weight(FontWeight::SEMIBOLD).child(title))
        .child(
            div()
                .max_w(px(360.))
                .text_sm()
                .text_center()
                .text_color(hex(GRAPHITE))
                .child(body),
        )
}

fn render_qa_tab(issues: &[QaIssue]) -> impl IntoElement {
    if issues.is_empty() {
        return empty_state(
            IconName::CircleCheck,
            "Không có cảnh báo",
            "Không thấy lỗi glyph `ƣ`, ký hiệu độ `°` bị mất, hay bảng bị gộp ô.",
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
        .children(issues.iter().map(|issue| {
            let high = issue.severity == QaSeverity::High;
            let (tone, wash) = if high {
                (DANGER, DANGER_WASH)
            } else {
                (WARNING, WARNING_WASH)
            };
            h_flex()
                .flex_shrink_0()
                .items_start()
                .p_3()
                .gap_3()
                .rounded(px(8.))
                .border_1()
                .border_color(hex(RULE))
                .bg(hex(PAPER))
                .child(
                    div()
                        .mt(px(1.))
                        .size(px(24.))
                        .flex_shrink_0()
                        .flex()
                        .items_center()
                        .justify_center()
                        .rounded(px(6.))
                        .bg(hex(wash))
                        .text_color(hex(tone))
                        .child(Icon::new(IconName::TriangleAlert).size(px(14.))),
                )
                .child(
                    v_flex()
                        .flex_1()
                        .min_w_0()
                        .gap_1()
                        .child(
                            h_flex()
                                .justify_between()
                                .gap_2()
                                .child(
                                    div()
                                        .text_sm()
                                        .font_weight(FontWeight::MEDIUM)
                                        .child(issue.title.clone()),
                                )
                                .child(
                                    div()
                                        .flex_shrink_0()
                                        .text_xs()
                                        .text_color(hex(GRAPHITE))
                                        .child(format!("Dòng {}", issue.line)),
                                ),
                        )
                        .child(
                            div()
                                .px_2()
                                .py_1()
                                .rounded(px(4.))
                                .bg(hex(SIDEBAR))
                                .text_xs()
                                .text_color(hex(GRAPHITE))
                                .child(issue.snippet.clone()),
                        ),
                )
        }))
        .into_any_element()
}
