//! The sidebar, laid out like the frontend's /management: the logo, the
//! document, the views as navigation, and one footer menu holding the
//! extraction settings and the MinerU environment.

use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonRounded};
use gpui_kit::component::menu::{DropdownMenu, PopupMenu};
use gpui_kit::component::sidebar::{
    Sidebar, SidebarGroup, SidebarMenu, SidebarMenuItem, SidebarToggleButton,
};
use gpui_kit::component::{Icon, h_flex, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::account::Account;
use super::chrome::{count_badge, menu_action};
use super::{DocTab, StudioApp};
use crate::models::{EngineKind, OcrMode};
use crate::qa::run_clinical_qa;
use crate::theme::{CITE, DANGER, DANGER_WASH, GRAPHITE, INK, SECONDARY, SPARK, hex, hex_a};

const AMBER: u32 = 0xf79009;

fn engine_label(kind: EngineKind) -> &'static str {
    match kind {
        EngineKind::MinerUStandard => "MinerU Standard",
        EngineKind::MinerUAdvanced => "MinerU Advanced",
        EngineKind::MinerUFlash => "MinerU Flash",
        EngineKind::RustPdfInspector => "pdf-inspector",
    }
}

impl StudioApp {
    pub(super) fn render_sidebar(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let issues = run_clinical_qa(&self.markdown).len();
        let active_blocks = self.blocks.iter().filter(|b| !b.excluded).count();

        let view = |tab: DocTab, label: &'static str, icon: IconName, cx: &mut Context<Self>| {
            SidebarMenuItem::new(label)
                .icon(Icon::new(icon))
                .active(self.doc_tab == tab)
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.doc_tab = tab;
                    this.editing_block_id = None;
                    cx.notify();
                }))
        };

        let document = match &self.file_name {
            Some(name) => SidebarMenuItem::new(name.clone()).icon(Icon::new(IconName::FileText)),
            None => SidebarMenuItem::new("Mở PDF…").icon(Icon::new(IconName::FolderOpen)),
        }
        .on_click(cx.listener(|this, _, window, cx| this.open_pdf(window, cx)));

        Sidebar::new("sidebar")
            .w(px(240.))
            .collapsible(true)
            .collapsed(self.sidebar_collapsed)
            .header(self.render_brand(cx))
            .child(SidebarGroup::new("Tài liệu").child(SidebarMenu::new().child(document)))
            .child(
                SidebarGroup::new("Duyệt").child(
                    SidebarMenu::new()
                        .child(view(DocTab::Markdown, "Markdown", IconName::ScanText, cx))
                        .child(view(DocTab::Blocks, "Khối", IconName::ListChecks, cx).when(
                            active_blocks > 0,
                            |item| {
                                item.suffix(move |_, _| {
                                    count_badge(active_blocks, GRAPHITE, SECONDARY)
                                })
                            },
                        ))
                        .child(
                            view(DocTab::Qa, "Kiểm tra", IconName::TriangleAlert, cx).when(
                                issues > 0,
                                |item| {
                                    item.suffix(move |_, _| {
                                        count_badge(issues, DANGER, DANGER_WASH)
                                    })
                                },
                            ),
                        )
                        .child(view(DocTab::Source, "Mã nguồn", IconName::FileText, cx)),
                ),
            )
            .children(self.render_drafts_group(cx))
            .child(
                SidebarGroup::new("Tài khoản")
                    .child(SidebarMenu::new().child(self.account_item(cx))),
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
                el.when(!self.blocks.is_empty(), |el| {
                    el.child(self.render_progress())
                })
                .child(self.render_activity())
            })
            .child(trigger)
    }

    /// Status tone and one line about the engine's readiness.
    fn environment_summary(&self) -> (u32, String) {
        if self.setting_up {
            return (AMBER, "Đang khởi tạo MinerU…".to_owned());
        }
        if self.engine.mineru_tier().is_none() {
            return (SPARK, "Sẵn sàng".to_owned());
        }
        let ocr = format!("OCR {}", self.ocr_mode.label());
        match &self.env {
            None => (0x98a2b3, "Đang kiểm tra môi trường…".to_owned()),
            Some(env) if env.python_missing => (DANGER, "Chưa có Python".to_owned()),
            Some(env) if env.mineru_version.is_none() => (DANGER, "Chưa cài MinerU".to_owned()),
            Some(env) if !env.models_ready => (AMBER, format!("{ocr} · thiếu model")),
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
                    .unwrap_or_else(|| "CPU".to_owned());
                (SPARK, format!("{ocr} · {device}"))
            }
        }
    }

    /// A short menu, as in the frontend: the state on top, the two choices as
    /// submenus, then the one action.
    fn settings_menu(
        &self,
        cx: &mut Context<Self>,
    ) -> impl Fn(PopupMenu, &mut Window, &mut Context<PopupMenu>) -> PopupMenu + 'static + use<>
    {
        let this = cx.entity().downgrade();
        let engine = self.engine;
        let ocr_mode = self.ocr_mode;
        let (_, summary) = self.environment_summary();
        let can_setup = !self.setting_up;
        let signed_in = matches!(self.account, Account::SignedIn(_));

        move |menu, window, cx| {
            let engines = this.clone();
            let modes = this.clone();
            menu.min_w(px(224.))
                .label(summary.clone())
                .separator()
                .submenu_with_icon(
                    Some(Icon::new(IconName::Cpu)),
                    "Bộ trích xuất",
                    window,
                    cx,
                    move |menu, _, _| {
                        EngineKind::ALL.into_iter().fold(menu, |menu, kind| {
                            menu.item(
                                menu_action(&engines, engine_label(kind), move |app, _, cx| {
                                    app.engine = kind;
                                    cx.notify();
                                })
                                .checked(engine == kind),
                            )
                        })
                    },
                )
                .when(engine.mineru_tier().is_some(), |menu| {
                    menu.submenu_with_icon(
                        Some(Icon::new(IconName::ScanText)),
                        "Chế độ OCR",
                        window,
                        cx,
                        move |menu, _, _| {
                            OcrMode::ALL.into_iter().fold(menu, |menu, mode| {
                                menu.item(
                                    menu_action(&modes, mode.label(), move |app, _, cx| {
                                        app.ocr_mode = mode;
                                        cx.notify();
                                    })
                                    .checked(ocr_mode == mode),
                                )
                            })
                        },
                    )
                })
                .separator()
                .item(
                    menu_action(&this, "Khởi tạo lại MinerU", |app, _, cx| {
                        app.start_auto_setup(cx);
                    })
                    .icon(Icon::new(IconName::RefreshCw))
                    .disabled(!can_setup),
                )
                .when(signed_in, |menu| {
                    menu.separator().item(
                        menu_action(&this, "Đăng xuất", |app, _, cx| app.sign_out(cx))
                            .icon(Icon::new(IconName::LogOut)),
                    )
                })
        }
    }

    /// How many of the blocks worth reviewing are approved.
    pub(super) fn review_progress(&self) -> (usize, usize) {
        let active = self.blocks.iter().filter(|b| !b.excluded);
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
            .child(
                div()
                    .h(px(4.))
                    .w_full()
                    .rounded_full()
                    .bg(hex(SECONDARY))
                    .child(
                        div()
                            .h_full()
                            .w(relative(fraction))
                            .rounded_full()
                            .bg(hex(SPARK)),
                    ),
            )
    }

    /// What the app is doing, or what it last did.
    fn render_activity(&self) -> impl IntoElement {
        let busy = self.busy() || self.rendering_page;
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
                el.child(
                    div()
                        .pt(px(1.))
                        .text_color(hex(CITE))
                        .child(Icon::new(IconName::LoaderCircle).size(px(13.))),
                )
            })
            .child(div().flex_1().min_w_0().line_clamp(3).child(text))
    }
}
