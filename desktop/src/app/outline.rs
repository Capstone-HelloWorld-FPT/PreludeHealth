//! Outline & Chunks preview tab with deterministic QA Gate Checklist and submission actions.

use gpui_kit::assets::IconName;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::{Disableable, Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::StudioApp;
use crate::drafts::{OutlinePreview, RevisionStatus};
use crate::theme::{DANGER, GRAPHITE, INK, PAPER, RULE, SPARK, WARNING, WARNING_WASH, hex, hex_a};
use crate::ui::{self, BadgeVariant};

impl StudioApp {
    pub(super) fn render_outline_tab(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let Some(draft) = &self.doc.draft else {
            return v_flex()
                .flex_1()
                .min_h_0()
                .p_6()
                .child(ui::alert(
                    "outline-no-draft",
                    "Hãy tải bản nháp lên quyết định trước để xem Mục lục, Chunks thực tế và kiểm tra QA Gates trước khi gửi duyệt.",
                    IconName::Layers,
                    false,
                ))
                .into_any_element();
        };

        let revision_id = draft.revision_id;
        let status = draft.status;
        let loading = draft.loading_outline;
        let outline = draft.outline.as_ref();

        v_flex()
            .flex_1()
            .min_h_0()
            .id("outline-scroll")
            .overflow_y_scroll()
            .p_6()
            .gap_4()
            .child(self.render_outline_header(revision_id, status, loading, outline, cx))
            .when_some(outline, |el, preview| {
                el.child(self.render_qa_gates(preview, cx))
                    .child(self.render_chunks_preview(preview, cx))
            })
            .when(outline.is_none() && !loading, |el| {
                el.child(ui::alert(
                    "outline-empty",
                    "Bấm Làm mới để tải cấu trúc mục lục và các đoạn trích tìm kiếm.",
                    IconName::RefreshCw,
                    false,
                ))
            })
            .into_any_element()
    }

    fn render_outline_header(
        &self,
        revision_id: i64,
        status: RevisionStatus,
        loading: bool,
        outline: Option<&OutlinePreview>,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let unsent = self.unsent_blocks();
        let can_submit = outline.is_some_and(|p| p.report.can_submit)
            && unsent == 0
            && status == RevisionStatus::Draft
            && !self.sending;
        let submit_blocker = if status != RevisionStatus::Draft || can_submit {
            None
        } else if unsent > 0 {
            Some(format!("Còn {unsent} khối mới chưa tải lên máy chủ."))
        } else if let Some(p) = outline {
            p.report
                .blocking_errors
                .first()
                .map(|e| format!("Chưa thể gửi duyệt: {}", e.message))
        } else {
            Some("Đang tải báo cáo kiểm tra QA…".to_owned())
        };

        v_flex()
            .w_full()
            .gap_2()
            .child(
                h_flex()
                    .w_full()
                    .gap_2()
                    .p_3()
                    .rounded(px(8.))
                    .border_1()
                    .border_color(hex(RULE))
                    .bg(hex(PAPER))
                    .child(
                        v_flex()
                            .flex_1()
                            .min_w_0()
                            .child(
                                div()
                                    .text_sm()
                                    .font_weight(FontWeight::SEMIBOLD)
                                    .text_color(hex(INK))
                                    .child(match status {
                                        RevisionStatus::Draft => "Bản nháp chung · Lưu tự động lên máy chủ",
                                        RevisionStatus::InReview => "Đã gửi duyệt · Đang chờ kiểm duyệt trên Web",
                                        RevisionStatus::Approved => "Đã phê duyệt · Chờ xuất bản trên Web",
                                        _ => "Phiên bản đã khóa",
                                    }),
                            )
                            .when_some(outline, |el, p| {
                                let coverage = (p.report.stats.coverage_ratio * 100.0).round();
                                el.child(div().text_xs().text_color(hex(GRAPHITE)).child(format!(
                                    "{} bài · {} đoạn trích · Độ phủ {coverage:.0}% · Đã nối {} câu, {} bảng vắt trang",
                                    p.report.stats.article_count,
                                    p.report.stats.chunk_count,
                                    p.report.stats.stitched_paragraphs,
                                    p.report.stats.stitched_tables,
                                )))
                            })
                            .when_some(submit_blocker, |el, reason| {
                                el.child(div().text_xs().text_color(hex(DANGER)).child(reason))
                            }),
                    )
                    .child(
                        h_flex()
                            .flex_shrink_0()
                            .gap_2()
                            .child(
                                ui::small_button("refresh-outline")
                                    .ghost()
                                    .icon(Icon::new(IconName::RefreshCw))
                                    .label(if loading { "Đang tải…" } else { "Làm mới" })
                                    .disabled(loading)
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.load_outline(revision_id, cx);
                                    })),
                            )
                            .when(status == RevisionStatus::Draft, |el| {
                                el.child(
                                    ui::small_button("submit-review")
                                        .primary()
                                        .icon(Icon::new(IconName::Send))
                                        .label("Gửi duyệt")
                                        .disabled(!can_submit)
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            this.submit_draft(revision_id, cx);
                                        })),
                                )
                            })
                            .when(status == RevisionStatus::InReview, |el| {
                                el.child(
                                    ui::small_button("withdraw-review")
                                        .outline()
                                        .icon(Icon::new(IconName::RotateCcw))
                                        .label("Rút lại để sửa")
                                        .disabled(self.sending)
                                        .on_click(cx.listener(move |this, _, _, cx| {
                                            this.withdraw_draft(revision_id, cx);
                                        })),
                                )
                            }),
                    ),
            )
    }

    fn render_qa_gates(
        &self,
        preview: &OutlinePreview,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let blocking = &preview.report.blocking_errors;
        let warnings = &preview.report.warnings;

        v_flex()
            .w_full()
            .gap_2()
            .when(blocking.is_empty() && warnings.is_empty(), |el| {
                el.child(
                    h_flex()
                        .gap_2()
                        .p_3()
                        .rounded(px(8.))
                        .bg(hex_a(SPARK, 0.1))
                        .text_color(hex(SPARK))
                        .text_xs()
                        .font_weight(FontWeight::MEDIUM)
                        .child(Icon::new(IconName::CircleCheck).size(px(15.)))
                        .child("Tất cả QA Gates đều đạt (không thiếu trang, độ phủ 100%, không có cảnh báo)."),
                )
            })
            .when(!blocking.is_empty(), |el| {
                el.child(
                    v_flex()
                        .gap_1p5()
                        .p_3()
                        .rounded(px(8.))
                        .border_1()
                        .border_color(hex_a(DANGER, 0.35))
                        .bg(hex_a(DANGER, 0.06))
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::SEMIBOLD)
                                .text_color(hex(DANGER))
                                .child(format!("Lỗi chặn gửi duyệt ({})", blocking.len())),
                        )
                        .children(blocking.iter().enumerate().map(|(ix, issue)| {
                            let page = issue.page;
                            h_flex()
                                .gap_2()
                                .text_xs()
                                .text_color(hex(INK))
                                .child(div().flex_1().child(format!("• {}", issue.message)))
                                .when_some(page, |row, p| {
                                    row.child(
                                        ui::small_button(SharedString::from(format!("err-pg-{ix}")))
                                            .ghost()
                                            .label(format!("Tới tr. {p}"))
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.jump_to_page_in_markdown(p, cx);
                                            })),
                                    )
                                })
                        })),
                )
            })
            .when(!warnings.is_empty(), |el| {
                el.child(
                    v_flex()
                        .gap_1p5()
                        .p_3()
                        .rounded(px(8.))
                        .border_1()
                        .border_color(hex_a(WARNING, 0.4))
                        .bg(hex(WARNING_WASH))
                        .child(
                            div()
                                .text_xs()
                                .font_weight(FontWeight::SEMIBOLD)
                                .text_color(hex(WARNING))
                                .child(format!("Cảnh báo nên kiểm tra ({})", warnings.len())),
                        )
                        .children(warnings.iter().enumerate().map(|(ix, issue)| {
                            let page = issue.page;
                            h_flex()
                                .gap_2()
                                .text_xs()
                                .text_color(hex(INK))
                                .child(div().flex_1().child(format!("• {}", issue.message)))
                                .when_some(page, |row, p| {
                                    row.child(
                                        ui::small_button(SharedString::from(format!("warn-pg-{ix}")))
                                            .ghost()
                                            .label(format!("Tới tr. {p}"))
                                            .on_click(cx.listener(move |this, _, _, cx| {
                                                this.jump_to_page_in_markdown(p, cx);
                                            })),
                                    )
                                })
                        })),
                )
            })
    }

    fn render_chunks_preview(
        &self,
        preview: &OutlinePreview,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        v_flex()
            .w_full()
            .gap_3()
            .child(
                div()
                    .text_sm()
                    .font_weight(FontWeight::SEMIBOLD)
                    .text_color(hex(INK))
                    .child(format!("Xem trước {} đoạn trích RAG", preview.chunks.len())),
            )
            .children(preview.chunks.iter().enumerate().map(|(ix, chunk)| {
                let first_page = chunk.first_page;
                let page_label = if chunk.first_page == chunk.last_page {
                    format!("Tr. {}", chunk.first_page)
                } else {
                    format!("Tr. {}–{}", chunk.first_page, chunk.last_page)
                };
                let char_count = chunk.content.chars().count();
                v_flex()
                    .w_full()
                    .p_3()
                    .gap_2()
                    .rounded(px(8.))
                    .border_1()
                    .border_color(hex(RULE))
                    .bg(hex(PAPER))
                    .child(
                        h_flex()
                            .w_full()
                            .gap_2()
                            .child(
                                div()
                                    .flex_1()
                                    .min_w_0()
                                    .text_xs()
                                    .font_weight(FontWeight::SEMIBOLD)
                                    .text_color(hex(INK))
                                    .truncate()
                                    .child(format!("#{} · {}", ix + 1, chunk.heading)),
                            )
                            .child(ui::badge(
                                format!("{char_count} ký tự"),
                                BadgeVariant::Secondary,
                            ))
                            .child(
                                ui::small_button(SharedString::from(format!("chunk-pg-{ix}")))
                                    .ghost()
                                    .label(page_label)
                                    .on_click(cx.listener(move |this, _, _, cx| {
                                        this.jump_to_page_in_markdown(first_page, cx);
                                    })),
                            ),
                    )
                    .child(
                        div()
                            .text_xs()
                            .text_color(hex(INK))
                            .child(chunk.content.clone()),
                    )
            }))
    }
}
