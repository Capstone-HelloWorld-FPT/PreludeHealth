//! The source PDF page with MinerU's layout regions over it. Regions follow
//! the MinerU webui: a faint type-colored frame, a stronger frame and wash
//! when the block is hovered or selected on either side.

use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::menu::DropdownMenu;
use gpui_kit::component::{Icon, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::StudioApp;
use super::chrome::{button, icon_button, menu_action, toolbar};
use crate::models::ReviewBlock;
use crate::theme::{CANVAS, CITE, GRAPHITE, PAPER, RULE, SPARK, block_kind, hex, hex_a};

/// Width of the page at 100% zoom.
const PAGE_WIDTH: f32 = 600.;

impl StudioApp {
    pub(super) fn render_pdf_pane(&self, cx: &mut Context<Self>) -> impl IntoElement {
        v_flex()
            .size_full()
            .bg(hex(CANVAS))
            .child(self.render_pdf_toolbar(cx))
            .child(
                div()
                    .id("pdf-scroll")
                    .flex_1()
                    .min_h_0()
                    .overflow_scroll()
                    .p_6()
                    .flex()
                    .justify_center()
                    .items_start()
                    .child(self.render_pdf_page(cx)),
            )
    }

    fn render_pdf_toolbar(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let has_pdf = self.pdf_path.is_some();
        let can_prev = has_pdf && self.current_page > 1;
        let can_next = has_pdf && (self.total_pages == 0 || self.current_page < self.total_pages);
        let can_parse =
            has_pdf && !self.parsing && !(self.setting_up && self.engine.mineru_tier().is_some());

        toolbar()
            .gap_1()
            .child(
                icon_button("prev-page", IconName::ChevronLeft, can_prev).when(can_prev, |el| {
                    el.on_click(cx.listener(|this, _, window, cx| {
                        this.go_to_page(this.current_page - 1, window, cx);
                    }))
                }),
            )
            .child(
                div()
                    .min_w(px(68.))
                    .text_center()
                    .text_sm()
                    .child(if self.total_pages > 0 {
                        format!("{} / {}", self.current_page, self.total_pages)
                    } else {
                        "– / –".to_owned()
                    }),
            )
            .child(
                icon_button("next-page", IconName::ChevronRight, can_next).when(can_next, |el| {
                    el.on_click(cx.listener(|this, _, window, cx| {
                        this.go_to_page(this.current_page + 1, window, cx);
                    }))
                }),
            )
            .child(div().flex_1())
            .child(self.render_view_menu(cx))
            .when(self.engine.mineru_tier().is_some() && has_pdf, |el| {
                el.child(self.render_range_menu(cx))
            })
            .child(
                button("run-parse")
                    .primary()
                    .icon(Icon::new(IconName::Sparkles))
                    .label(if self.parsing {
                        "Đang trích xuất…"
                    } else {
                        "Trích xuất"
                    })
                    .loading(self.parsing)
                    .disabled(!can_parse)
                    .on_click(cx.listener(|this, _, window, cx| this.run_parse(window, cx))),
            )
    }

    /// Zoom and overlay options, folded into one menu.
    fn render_view_menu(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let this = cx.entity().downgrade();
        let zoom = self.zoom;
        let show_overlay = self.show_overlay;
        let page_sync = self.page_sync;

        button("view-menu")
            .ghost()
            .icon(Icon::new(IconName::Eye))
            .label(format!("{}%", (zoom * 100.0).round() as u32))
            .dropdown_caret(true)
            .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                menu.min_w(px(220.))
                    .item(
                        menu_action(&this, "Phóng to", |app, _, cx| {
                            app.zoom = (app.zoom + 0.1).min(2.0);
                            cx.notify();
                        })
                        .icon(Icon::new(IconName::ZoomIn))
                        .disabled(zoom >= 2.0),
                    )
                    .item(
                        menu_action(&this, "Thu nhỏ", |app, _, cx| {
                            app.zoom = (app.zoom - 0.1).max(0.6);
                            cx.notify();
                        })
                        .icon(Icon::new(IconName::ZoomOut))
                        .disabled(zoom <= 0.6),
                    )
                    .item(menu_action(
                        &this,
                        "Kích thước gốc (100%)",
                        |app, _, cx| {
                            app.zoom = 1.0;
                            cx.notify();
                        },
                    ))
                    .separator()
                    .item(
                        menu_action(&this, "Khung bố cục", |app, _, cx| {
                            app.show_overlay = !app.show_overlay;
                            cx.notify();
                        })
                        .checked(show_overlay),
                    )
                    .item(
                        menu_action(&this, "Đồng bộ trang với Markdown", |app, _, cx| {
                            app.page_sync = !app.page_sync;
                            cx.notify();
                        })
                        .checked(page_sync),
                    )
            })
    }

    /// Which pages "Trích xuất" reads, as presets around the current page.
    fn render_range_menu(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let this = cx.entity().downgrade();
        let (start, end) = (self.start_page, self.end_page);
        let current = self.current_page;
        let total = self.total_pages.max(current);
        let ten = (current + 9).min(total);
        let presets = [
            (format!("Trang hiện tại ({current})"), current, current),
            (
                format!("10 trang từ trang {current} ({current}–{ten})"),
                current,
                ten,
            ),
            (format!("Cả tài liệu (1–{total})"), 1, total),
        ];

        button("range-menu")
            .outline()
            .label(if start == end {
                format!("Trang {start}")
            } else {
                format!("Trang {start}–{end}")
            })
            .dropdown_caret(true)
            .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                let mut menu = menu.min_w(px(240.)).label("Phạm vi trích xuất");
                for (label, from, to) in presets.clone() {
                    menu = menu.item(
                        menu_action(&this, label, move |app, _, cx| {
                            app.start_page = from;
                            app.end_page = to;
                            cx.notify();
                        })
                        .checked(start == from && end == to),
                    );
                }
                menu
            })
    }

    fn render_pdf_page(&self, cx: &mut Context<Self>) -> AnyElement {
        let Some(rendered) = self.rendered_page.as_ref() else {
            return if self.rendering_page {
                v_flex()
                    .mt_20()
                    .items_center()
                    .gap_2()
                    .text_sm()
                    .text_color(hex(GRAPHITE))
                    .child(
                        Icon::new(IconName::LoaderCircle)
                            .size(px(20.))
                            .text_color(hex(CITE)),
                    )
                    .child("Đang hiển thị trang PDF…")
                    .into_any_element()
            } else {
                self.render_pdf_empty(cx).into_any_element()
            };
        };

        let aspect = rendered.height as f32 / rendered.width.max(1) as f32;
        let page_w = PAGE_WIDTH * self.zoom;
        let page_h = page_w * aspect;

        div()
            .relative()
            .flex_shrink_0()
            .w(px(page_w))
            .h(px(page_h))
            .bg(hex(PAPER))
            .shadow_md()
            .child(img(rendered.image_path.clone()).w(px(page_w)).h(px(page_h)))
            .children(
                self.blocks
                    .iter()
                    .filter(|b| b.page == self.current_page)
                    .map(|block| self.render_region(block, page_w, page_h, cx)),
            )
            .when(self.rendering_page, |el| {
                el.child(
                    div()
                        .absolute()
                        .top_3()
                        .right_3()
                        .p_1p5()
                        .rounded_full()
                        .bg(hex(PAPER))
                        .shadow_sm()
                        .text_color(hex(CITE))
                        .child(Icon::new(IconName::LoaderCircle).size(px(14.))),
                )
            })
            .into_any_element()
    }

    fn render_region(
        &self,
        block: &ReviewBlock,
        page_w: f32,
        page_h: f32,
        cx: &mut Context<Self>,
    ) -> impl IntoElement + use<> {
        let [x1, y1, x2, y2] = block.bbox;
        let kind = block_kind(&block.block_type);
        let selected = self.selected_block_id.as_deref() == Some(block.id.as_str());
        let hovered = self.hovered_block_id.as_deref() == Some(block.id.as_str());
        let emphasized = selected || hovered;
        let id_click = block.id.clone();
        let id_hover = block.id.clone();

        let (line, strong) = if block.excluded {
            (hex_a(0x94a3b8, 0.7), hex(0x64748b))
        } else {
            (kind.line(), kind.strong())
        };

        div()
            .id(SharedString::from(format!("region-{}", block.id)))
            .absolute()
            .left(px(x1 * page_w - 2.))
            .top(px(y1 * page_h - 2.))
            .w(px((x2 - x1).max(0.005) * page_w + 4.))
            .h(px((y2 - y1).max(0.005) * page_h + 4.))
            .rounded(px(2.))
            .cursor_pointer()
            .border_1()
            .border_color(if self.show_overlay || emphasized {
                line
            } else {
                transparent_black()
            })
            .when(hovered && !selected, |el| {
                el.border_color(strong).bg(kind.wash(0.06))
            })
            .when(selected, |el| {
                el.border_2().border_color(strong).bg(kind.wash(0.1))
            })
            .when(block.excluded, |el| el.bg(hex_a(0x94a3b8, 0.12)))
            .on_hover(cx.listener(move |this, hovered: &bool, _, cx| {
                this.set_hovered_block(&id_hover, *hovered, cx);
            }))
            .on_click(cx.listener(move |this, _, window, cx| {
                this.select_block(id_click.clone(), true, window, cx);
            }))
            .when(self.show_overlay || emphasized, |el| {
                el.child(region_label(block, emphasized, strong))
            })
    }

    fn render_pdf_empty(&self, cx: &mut Context<Self>) -> impl IntoElement {
        v_flex()
            .mt_20()
            .w(px(380.))
            .items_center()
            .p_8()
            .gap_2()
            .rounded(px(12.))
            .bg(hex(PAPER))
            .border_1()
            .border_color(hex(RULE))
            .child(
                div()
                    .mb_2()
                    .size(px(48.))
                    .flex()
                    .items_center()
                    .justify_center()
                    .rounded_full()
                    .bg(hex(0xedf2ff))
                    .text_color(hex(CITE))
                    .child(Icon::new(IconName::ScanText).size(px(22.))),
            )
            .child(
                div()
                    .text_lg()
                    .font_weight(FontWeight::SEMIBOLD)
                    .child("Chưa có tài liệu"),
            )
            .child(
                div()
                    .text_sm()
                    .text_center()
                    .text_color(hex(GRAPHITE))
                    .child(
                        "Mở một PDF hướng dẫn của Bộ Y tế. Sau khi trích xuất, mỗi khối nội dung \
                         sẽ được khoanh trên trang để đối chiếu với Markdown.",
                    ),
            )
            .child(
                div().mt_3().child(
                    button("open-pdf-empty")
                        .primary()
                        .icon(Icon::new(IconName::FolderOpen))
                        .label("Mở PDF…")
                        .on_click(cx.listener(|this, _, window, cx| this.open_pdf(window, cx))),
                ),
            )
    }
}

/// The region's reading order in the page margin beside it; when the
/// region is emphasized, its type too, on a white tag above the corner.
fn region_label(block: &ReviewBlock, emphasized: bool, strong: Hsla) -> impl IntoElement {
    let kind = block_kind(&block.block_type);
    let number = block.index + 1;
    let text = match (emphasized, block.reviewed) {
        (true, true) => format!("{number} · {} ✓", kind.label),
        (true, false) => format!("{number} · {}", kind.label),
        (false, true) => format!("{number} ✓"),
        (false, false) => number.to_string(),
    };

    div()
        .absolute()
        .when(emphasized, |el| el.top(px(-16.)).left(px(-2.)))
        .when(!emphasized, |el| {
            el.top(px(0.)).right(relative(1.)).mr(px(2.))
        })
        .px(px(3.))
        .h(px(14.))
        .flex()
        .items_center()
        .whitespace_nowrap()
        .rounded(px(2.))
        .text_size(px(10.))
        .font_weight(FontWeight::SEMIBOLD)
        .text_color(if block.reviewed && !emphasized {
            hex(SPARK)
        } else {
            strong
        })
        .bg(hex_a(PAPER, if emphasized { 1.0 } else { 0.85 }))
        .when(emphasized, |el| el.border_1().border_color(strong))
        .child(text)
}
