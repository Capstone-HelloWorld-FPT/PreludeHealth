//! The source PDF page with PP-DocLayoutV4 layout regions over it. Regions
//! show a faint type-colored frame, and a stronger frame and wash when the
//! block is hovered or selected on either side.

use gpui_kit::assets::IconName;
use gpui_kit::base::Disableable;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::empty::EmptyContent;
use gpui_kit::component::input::{Input, InputEvent, InputState};
use gpui_kit::component::menu::DropdownMenu;
use gpui_kit::component::popover::Popover;
use gpui_kit::component::{Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::StudioApp;
use super::chrome::menu_action;
use crate::models::ReviewBlock;
use crate::theme::{CANVAS, GRAPHITE, PAPER, RULE, SPARK, block_kind, hex, hex_a};
use crate::ui;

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
        let has_pdf = self.doc.pdf_path.is_some();
        let can_prev = has_pdf && self.doc.current_page > 1;
        let can_next =
            has_pdf && (self.doc.total_pages == 0 || self.doc.current_page < self.doc.total_pages);
        let can_parse = has_pdf && !self.parsing && !(self.setting_up && self.engine.uses_paddle());

        ui::toolbar("pdf-toolbar")
            .gap_1()
            .content(
                ui::ghost_icon_button("prev-page", IconName::ChevronLeft, can_prev)
                    .tooltip("Trang trước (Alt+←)")
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.go_to_page(this.doc.current_page - 1, cx);
                    })),
            )
            .content(div().min_w(px(68.)).text_center().text_sm().child(
                if self.doc.total_pages > 0 {
                    format!("{} / {}", self.doc.current_page, self.doc.total_pages)
                } else {
                    "– / –".to_owned()
                },
            ))
            .content(
                ui::ghost_icon_button("next-page", IconName::ChevronRight, can_next)
                    .tooltip("Trang sau (Alt+→)")
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.go_to_page(this.doc.current_page + 1, cx);
                    })),
            )
            .content(div().flex_1())
            .content(self.render_view_menu(cx))
            .when(self.engine.uses_paddle() && has_pdf, |el| {
                el.content(self.render_range_menu(cx))
            })
            .when(self.parsing, |el| {
                el.content(
                    ui::button("cancel-parse")
                        .ghost()
                        .icon(Icon::new(IconName::X))
                        .label("Hủy")
                        .on_click(cx.listener(|this, _, _, cx| this.cancel_parse(cx))),
                )
            })
            .content(
                ui::button("run-parse")
                    .primary()
                    .icon(Icon::new(IconName::Sparkles))
                    .label(if self.parsing {
                        "Đang trích xuất…"
                    } else {
                        "Trích xuất"
                    })
                    .loading(self.parsing)
                    .disabled(!can_parse)
                    .on_click(cx.listener(|this, _, window, cx| this.request_parse(window, cx))),
            )
    }

    /// Zoom and overlay options, folded into one menu.
    fn render_view_menu(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let this = cx.entity().downgrade();
        let zoom = self.zoom;
        let show_overlay = self.show_overlay;
        let page_sync = self.page_sync;

        ui::button("view-menu")
            .ghost()
            .icon(Icon::new(IconName::Eye))
            .label(format!("{}%", (zoom * 100.0).round() as u32))
            .dropdown_caret(true)
            .dropdown_menu_with_anchor(Anchor::TopRight, move |menu, _, _| {
                ui::menu(menu)
                    .min_w(px(220.))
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

    /// The pages "Trích xuất" reads. A last page before the first one, as while
    /// it is being typed, means the first page alone.
    pub(super) fn page_range(&self) -> (u32, u32) {
        (self.start_page, self.end_page.max(self.start_page))
    }

    pub(super) fn on_range_input(
        &mut self,
        input: &Entity<InputState>,
        event: &InputEvent,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        match event {
            InputEvent::Change => {
                let Ok(page) = input.read(cx).value().trim().parse::<u32>() else {
                    return;
                };
                let page = page.clamp(1, self.doc.total_pages.max(1));
                if *input == self.start_input {
                    self.start_page = page;
                } else {
                    self.end_page = page;
                }
                cx.notify();
            }
            InputEvent::Blur | InputEvent::PressEnter { .. } => self.sync_range_inputs(window, cx),
            InputEvent::Focus => {}
        }
    }

    /// Writes the range in effect back into its two fields.
    fn sync_range_inputs(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let (start, end) = self.page_range();
        self.end_page = end;
        for (input, page) in [(&self.start_input, start), (&self.end_input, end)] {
            input.update(cx, |input, cx| {
                input.set_value(page.to_string(), window, cx);
            });
        }
        cx.notify();
    }

    /// Which pages "Trích xuất" reads: two fields to type them, and shortcuts.
    fn render_range_menu(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let this = cx.entity().downgrade();
        let on_open = this.clone();
        let (start, end) = self.page_range();
        let current = self.doc.current_page;
        let total = self.doc.total_pages.max(current);
        let ten = (current + 9).min(total);
        let presets = [
            ("Chỉ trang đang xem", current, current),
            ("10 trang từ trang đang xem", current, ten),
            ("Cả tài liệu", 1, total),
        ];
        let start_input = self.start_input.clone();
        let end_input = self.end_input.clone();

        Popover::new("range-popover")
            .anchor(Anchor::TopRight)
            .trigger(
                ui::button("range-menu")
                    .outline()
                    .label(if start == end {
                        format!("Trang {start}")
                    } else {
                        format!("Trang {start}–{end}")
                    })
                    .dropdown_caret(true),
            )
            .on_open_change(move |open, window, cx| {
                if *open {
                    let _ = on_open.update(cx, |app, cx| app.sync_range_inputs(window, cx));
                }
            })
            .content(move |_, _, cx| {
                let popover = cx.entity();
                let field = |label: &'static str, input: &Entity<InputState>| {
                    v_flex()
                        .flex_1()
                        .gap_1()
                        .child(div().text_xs().text_color(hex(GRAPHITE)).child(label))
                        .child(ui::filled(Input::new(input)).aria_label(label))
                };

                v_flex()
                    .w(px(256.))
                    .gap_3()
                    .child(
                        div()
                            .text_sm()
                            .font_weight(FontWeight::MEDIUM)
                            .child("Trang cần trích xuất"),
                    )
                    .child(
                        h_flex()
                            .gap_2()
                            .child(field("Từ trang", &start_input))
                            .child(field("Đến trang", &end_input)),
                    )
                    .child(
                        v_flex()
                            .gap_1()
                            .children(presets.into_iter().enumerate().map(
                                |(ix, (label, from, to))| {
                                    let this = this.clone();
                                    let popover = popover.clone();
                                    let pages = if from == to {
                                        from.to_string()
                                    } else {
                                        format!("{from}–{to}")
                                    };
                                    ui::small_button(("range-preset", ix))
                                        .ghost()
                                        .w_full()
                                        .child(
                                            h_flex()
                                                .w_full()
                                                .justify_between()
                                                .gap_2()
                                                .text_sm()
                                                .child(label)
                                                .child(
                                                    div().text_color(hex(GRAPHITE)).child(pages),
                                                ),
                                        )
                                        .on_click(move |_, window, cx| {
                                            let _ = this.update(cx, |app, cx| {
                                                app.start_page = from;
                                                app.end_page = to;
                                                app.sync_range_inputs(window, cx);
                                            });
                                            popover.update(cx, |popover, cx| {
                                                popover.dismiss(window, cx);
                                            });
                                        })
                                },
                            )),
                    )
            })
    }

    fn render_pdf_page(&self, cx: &mut Context<Self>) -> AnyElement {
        let Some(rendered) = self.doc.rendered_page.as_ref() else {
            return if self.doc.rendering_page {
                v_flex()
                    .mt_20()
                    .items_center()
                    .gap_2()
                    .text_sm()
                    .text_color(hex(GRAPHITE))
                    .child(ui::spinner(20.))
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
                self.doc
                    .blocks
                    .iter()
                    .filter(|b| b.page == self.doc.current_page)
                    .map(|block| self.render_region(block, page_w, page_h, cx)),
            )
            .when(self.doc.rendering_page, |el| {
                el.child(
                    div()
                        .absolute()
                        .top_3()
                        .right_3()
                        .p_1p5()
                        .rounded_full()
                        .bg(hex(PAPER))
                        .shadow_sm()
                        .child(ui::spinner(14.)),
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
        let selected = self.doc.selected_block_id.as_deref() == Some(block.id.as_str());
        let hovered = self.doc.hovered_block_id.as_deref() == Some(block.id.as_str());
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
            .on_click(cx.listener(move |this, _, _, cx| {
                this.select_block(id_click.clone(), true, cx);
            }))
            .when(self.show_overlay || emphasized, |el| {
                el.child(region_label(block, emphasized, strong))
            })
    }

    fn render_pdf_empty(&self, cx: &mut Context<Self>) -> impl IntoElement {
        div()
            .mt_20()
            .w(px(380.))
            .rounded(px(10.8))
            .bg(hex(PAPER))
            .border_1()
            .border_color(hex(RULE))
            .child(
                ui::empty(
                    IconName::ScanText,
                    "Chưa có tài liệu",
                    "Mở một PDF hướng dẫn của Bộ Y tế. Sau khi trích xuất, mỗi khối nội dung sẽ \
                     được khoanh trên trang để đối chiếu với Markdown.",
                )
                .content(
                    EmptyContent::new().child(
                        ui::button("open-pdf-empty")
                            .primary()
                            .icon(Icon::new(IconName::FolderOpen))
                            .label("Mở PDF…")
                            .on_click(cx.listener(|this, _, window, cx| this.open_pdf(window, cx))),
                    ),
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
