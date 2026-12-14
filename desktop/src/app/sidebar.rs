//! The sidebar, laid out like the frontend's /management: the logo, the
//! document, the views as navigation, and one footer menu holding the
//! extraction settings and the PaddleOCR-VL environment.

use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonRounded};
use gpui_kit::component::menu::{DropdownMenu, PopupMenu, PopupMenuItem};
use gpui_kit::component::sidebar::{
    Sidebar, SidebarGroup, SidebarMenu, SidebarMenuItem, SidebarToggleButton,
};
use gpui_kit::component::{Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::account::Account;
use super::chrome::menu_action;
use super::{DocTab, StudioApp};
use crate::models::EngineKind;
use crate::theme::{DANGER, GRAPHITE, INK, SPARK, hex, hex_a};
use crate::ui::{self, BadgeVariant};

const AMBER: u32 = 0xf79009;

/// When to pick each engine.
fn engine_hint(kind: EngineKind) -> &'static str {
    match kind {
        EngineKind::PaddleOcrVl18 => "PDF quét, bảng biểu; chọn được trang",
        EngineKind::RustPdfInspector => "PDF có sẵn chữ; nhanh, đọc cả tài liệu",
    }
}

/// A menu item with a title and, under it, what choosing it means.
fn described_item(
    this: &WeakEntity<StudioApp>,
    title: &'static str,
    hint: &'static str,
    action: impl Fn(&mut StudioApp, &mut Context<StudioApp>) + 'static,
) -> PopupMenuItem {
    let this = this.clone();
    PopupMenuItem::element(move |_, _| {
        v_flex()
            .py_1()
            .child(div().child(title))
            // Faded, not gray, so it turns cobalt with its row on hover.
            .child(div().text_xs().opacity(0.7).child(hint))
    })
    .accessibility_label(format!("{title}. {hint}"))
    .on_click(move |_, _, cx| {
        // The window may have closed with the menu open; nothing to do then.
        let _ = this.update(cx, |app, cx| action(app, cx));
    })
}

fn engine_label(kind: EngineKind) -> &'static str {
    match kind {
        EngineKind::PaddleOcrVl18 => "PaddleOCR-VL 1.8",
        EngineKind::RustPdfInspector => "pdf-inspector",
    }
}

impl StudioApp {
    pub(super) fn render_sidebar(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let issues = self.doc.qa_issues.len();
        let active_blocks = self.doc.blocks.iter().filter(|b| !b.excluded).count();

        let view = |tab: DocTab, label: &'static str, icon: IconName, cx: &mut Context<Self>| {
            SidebarMenuItem::new(label)
                .icon(Icon::new(icon))
                .active(self.doc_tab == tab)
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.doc_tab = tab;
                    this.doc.editing_block_id = None;
                    if tab == DocTab::Outline
                        && let Some(rev_id) = this.doc.draft.as_ref().map(|d| d.revision_id)
                    {
                        this.load_outline(rev_id, cx);
                    }
                    cx.notify();
                }))
        };

        let has_document = self.doc.draft.is_some() || self.doc.pdf_path.is_some();
        let has_shared_draft = self.doc.draft.is_some();
        let doc_group_title = self
            .doc
            .draft
            .as_ref()
            .map(|d| d.document_number.clone())
            .or_else(|| self.doc.file_name.clone())
            .unwrap_or_else(|| "Đang mở".to_owned());

        let mut workspace_menu = SidebarMenu::new().child(
            view(DocTab::Markdown, "Biên tập", IconName::ScanText, cx)
                .when(active_blocks > 0, |item| {
                    item.suffix(move |_, _| ui::badge(active_blocks, BadgeVariant::Secondary))
                }),
        );
        if has_shared_draft {
            workspace_menu = workspace_menu.child(view(
                DocTab::Outline,
                "Mục lục & Chunks",
                IconName::ListTree,
                cx,
            ));
        }
        workspace_menu = workspace_menu.child(
            view(DocTab::Qa, "Kiểm tra OCR", IconName::TriangleAlert, cx)
                .when(issues > 0, |item| {
                    item.suffix(move |_, _| ui::badge(issues, BadgeVariant::Destructive))
                }),
        );

        Sidebar::new("sidebar")
            .w(px(232.))
            .collapsible(true)
            .collapsed(self.sidebar_collapsed)
            .header(self.render_brand(cx))
            .child(
                SidebarGroup::new("Thư viện").child(SidebarMenu::new().child(view(
                    DocTab::Library,
                    "Quyết định Bộ Y tế",
                    IconName::BookOpen,
                    cx,
                ))),
            )
            .when(has_document, |sidebar| {
                sidebar.child(SidebarGroup::new(doc_group_title).child(workspace_menu))
            })
            .children(self.render_drafts_group(cx))
            .child(
                SidebarGroup::new("Tài khoản").child(SidebarMenu::new().child(self.account_item())),
            )
            .footer(self.render_sidebar_footer(cx))
    }

    fn render_brand(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let toggle = SidebarToggleButton::new()
            .collapsed(self.sidebar_collapsed)
            .on_click(cx.listener(|this, _, _, cx| {
                this.sidebar_collapsed = !this.sidebar_collapsed;
                cx.notify();
            }));

        if self.sidebar_collapsed {
            return h_flex().child(toggle).into_any_element();
        }

        h_flex()
            .w_full()
            .gap_2()
            .pl_1()
            .child(
                svg()
                    .path("brand/stride.svg")
                    .size(px(24.))
                    .text_color(hex(INK)),
            )
            .child(
                svg()
                    .path("brand/wordmark.svg")
                    .w(px(68.))
                    .h(px(11.))
                    .text_color(hex(INK)),
            )
            .child(
                div()
                    .text_sm()
                    .font_weight(FontWeight::SEMIBOLD)
                    .child("Studio"),
            )
            .child(div().flex_1())
            .child(toggle)
            .into_any_element()
    }

    /// The settings trigger, shaped like the frontend's account menu: one
    /// outlined row, 40px high, with a mark, a name and a "more" glyph.
    fn render_sidebar_footer(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let collapsed = self.sidebar_collapsed;
        let (tone, _) = self.environment_summary();

        let mark = div()
            .size(px(24.))
            .flex_shrink_0()
            .flex()
            .items_center()
            .justify_center()
            .rounded_full()
            .bg(hex_a(tone, 0.14))
            .text_color(hex(tone))
            .child(Icon::new(IconName::Cpu).size(px(14.)));

        let trigger = Button::new("settings-menu")
            .outline()
            .w_full()
            .h(px(40.))
            .px_2()
            .rounded(ButtonRounded::Size(px(8.4)))
            .child(
                h_flex()
                    .w_full()
                    .gap_2()
                    .child(mark)
                    .when(!collapsed, |el| {
                        el.child(
                            div()
                                .flex_1()
                                .min_w_0()
                                .text_sm()
                                .font_weight(FontWeight::MEDIUM)
                                .truncate()
                                .child(engine_label(self.engine)),
                        )
                        .child(
                            div()
                                .text_color(hex(GRAPHITE))
                                .child(Icon::new(IconName::Ellipsis).size(px(16.))),
                        )
                    }),
            )
            .dropdown_menu_with_anchor(Anchor::BottomLeft, self.settings_menu(cx));

        v_flex()
            .w_full()
            .gap_3()
            .when(!collapsed, |el| {
                el.when(!self.doc.blocks.is_empty(), |el| {
                    el.child(self.render_progress())
                })
                .child(self.render_activity())
            })
            // The status line is hidden when collapsed; keep showing that work goes on.
            .when(collapsed && self.busy(), |el| {
                el.child(h_flex().justify_center().child(ui::spinner(16.)))
            })
            .child(trigger)
    }

    /// Status tone and one line about the engine's readiness.
    fn environment_summary(&self) -> (u32, String) {
        if self.setting_up {
            return (AMBER, "Đang khởi tạo PaddleOCR-VL…".to_owned());
        }
        if !self.engine.uses_paddle() {
            return (SPARK, "Sẵn sàng".to_owned());
        }
        match &self.env {
            None => (0x98a2b3, "Đang kiểm tra môi trường…".to_owned()),
            Some(env) if env.paddle_version.is_none() => {
                (DANGER, "Chưa cài PaddleOCR-VL".to_owned())
            }
            Some(env) if !env.llama_ready => (AMBER, "Thiếu llama-server (Vulkan)".to_owned()),
            Some(env) if !env.models_ready => (AMBER, "Thiếu model PaddleOCR-VL".to_owned()),
            Some(env) => {
                let device = env
                    .gpu_name
                    .as_deref()
                    .and_then(|g| g.split(',').next())
                    // "NVIDIA GeForce RTX 4060 Laptop GPU" → "RTX 4060 Laptop"
                    .map(|g| {
                        g.trim()
                            .trim_start_matches("NVIDIA ")
                            .trim_start_matches("GeForce ")
                            .trim_end_matches(" GPU")
                            .to_owned()
                    })
                    .map(|gpu| format!("Vulkan · {gpu}"))
                    .unwrap_or_else(|| "Vulkan GPU".to_owned());
                (SPARK, device)
            }
        }
    }

    /// The state on top, then every choice in sight, each said in a line of
    /// its own, then the one action.
    fn settings_menu(
        &self,
        cx: &mut Context<Self>,
    ) -> impl Fn(PopupMenu, &mut Window, &mut Context<PopupMenu>) -> PopupMenu + 'static + use<>
    {
        let this = cx.entity().downgrade();
        let engine = self.engine;
        let use_layout_deform = self.use_layout_deform;
        let (_, summary) = self.environment_summary();
        let can_setup = !self.setting_up;
        let signed_in = matches!(self.account, Account::SignedIn(_));

        move |menu, _, _| {
            let menu = ui::menu(menu)
                .min_w(px(280.))
                .item(ui::menu_label(summary.clone()))
                .separator()
                .item(ui::menu_label("Cách đọc PDF"));
            EngineKind::ALL
                .into_iter()
                .fold(menu, |menu, kind| {
                    menu.item(
                        described_item(
                            &this,
                            engine_label(kind),
                            engine_hint(kind),
                            move |app, cx| {
                                app.engine = kind;
                                cx.notify();
                            },
                        )
                        .checked(engine == kind),
                    )
                })
                .when(engine.uses_paddle(), |menu| {
                    menu.separator().item(
                        described_item(
                            &this,
                            "Nắn trang cong, nghiêng",
                            "Cho bản quét hoặc chụp bị lệch",
                            |app, cx| {
                                app.use_layout_deform = !app.use_layout_deform;
                                cx.notify();
                            },
                        )
                        .checked(use_layout_deform),
                    )
                })
                .separator()
                .item(
                    menu_action(&this, "Khởi tạo lại PaddleOCR-VL", |app, _, cx| {
                        app.start_auto_setup(cx);
                    })
                    .icon(Icon::new(IconName::RefreshCw))
                    .disabled(!can_setup),
                )
                .item(
                    PopupMenuItem::new("Cách dùng và phím tắt")
                        .icon(Icon::new(IconName::Info))
                        .on_click(|_, window, cx| StudioApp::show_help(window, cx)),
                )
                .when(signed_in, |menu| {
                    menu.separator().item(
                        menu_action(&this, "Đăng xuất", |app, window, cx| {
                            app.request_sign_out(window, cx);
                        })
                        .icon(Icon::new(IconName::LogOut)),
                    )
                })
        }
    }

    /// How many of the blocks worth reviewing are approved.
    pub(super) fn review_progress(&self) -> (usize, usize) {
        let active = self.doc.blocks.iter().filter(|b| !b.excluded);
        (
            active.clone().filter(|b| b.reviewed).count(),
            active.count(),
        )
    }

    fn render_progress(&self) -> impl IntoElement {
        let (reviewed, active) = self.review_progress();
        let fraction = if active == 0 {
            0.
        } else {
            reviewed as f32 / active as f32
        };

        v_flex()
            .px_2()
            .gap_1p5()
            .child(
                h_flex()
                    .justify_between()
                    .text_xs()
                    .child(div().text_color(hex(GRAPHITE)).child("Đã duyệt"))
                    .child(
                        div()
                            .font_weight(FontWeight::MEDIUM)
                            .child(format!("{reviewed}/{active} khối")),
                    ),
            )
            .child(ui::progress("review-progress", fraction, SPARK))
    }

    /// What the app is doing, or what it last did.
    fn render_activity(&self) -> impl IntoElement {
        let busy = self.busy() || self.doc.rendering_page;
        let text = self
            .setup_step
            .clone()
            .or_else(|| self.status_message.clone())
            .unwrap_or_default();

        h_flex()
            .px_2()
            .gap_2()
            .items_start()
            .text_xs()
            .text_color(hex_a(INK, 0.7))
            .when(busy, |el| {
                el.child(div().pt(px(1.)).child(ui::spinner(13.)))
            })
            .child(div().flex_1().min_w_0().line_clamp(3).child(text))
    }
}
