//! Pieces the panes share: the toolbar row, the error banner, menu items
//! bound to the app, and small marks.

use gpui_kit::assets::IconName;
use gpui_kit::component::button::{Button, ButtonRounded};
use gpui_kit::component::menu::PopupMenuItem;
use gpui_kit::component::{Icon, h_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::StudioApp;
use crate::theme::{DANGER, DANGER_WASH, INK, PAPER, RULE, SECONDARY, hex};

/// The row atop each pane, as above the frontend's management tables.
pub(super) fn toolbar() -> Div {
    h_flex()
        .h(px(48.))
        .flex_shrink_0()
        .px_3()
        .gap_2()
        .bg(hex(PAPER))
        .border_b_1()
        .border_color(hex(RULE))
}

/// A button shaped like the frontend's default size: 32px high, rounded-2xl
/// (1.8 × the 6px radius), medium weight. Pick a variant on it as usual.
pub(super) fn button(id: impl Into<ElementId>) -> Button {
    Button::new(id)
        .rounded(ButtonRounded::Size(px(10.8)))
        .h(px(32.))
        .px_3()
        .font_weight(FontWeight::MEDIUM)
}

/// The frontend's `sm` size, for actions inside the content: 28px high.
pub(super) fn small_button(id: impl Into<ElementId>) -> Button {
    button(id).h(px(28.)).px_2p5()
}

/// An icon-only button in the frontend's `icon` size, 32px square.
pub(super) fn icon_only_button(id: impl Into<ElementId>, icon: IconName) -> Button {
    Button::new(id)
        .rounded(ButtonRounded::Size(px(10.8)))
        .size(px(32.))
        .icon(Icon::new(icon))
}

/// A square ghost button holding one icon.
pub(super) fn icon_button(
    id: impl Into<ElementId>,
    icon: IconName,
    enabled: bool,
) -> Stateful<Div> {
    div()
        .id(id)
        .size(px(32.))
        .flex()
        .items_center()
        .justify_center()
        .rounded(px(10.8))
        .text_color(hex(INK))
        .child(Icon::new(icon).size(px(16.)))
        .when(enabled, |el| {
            el.cursor_pointer().hover(|s| s.bg(hex(SECONDARY)))
        })
        .when(!enabled, |el| el.opacity(0.35))
}

/// A menu item that runs `action` on the app.
pub(super) fn menu_action(
    this: &WeakEntity<StudioApp>,
    label: impl Into<SharedString>,
    action: impl Fn(&mut StudioApp, &mut Window, &mut Context<StudioApp>) + 'static,
) -> PopupMenuItem {
    let this = this.clone();
    PopupMenuItem::new(label).on_click(move |_, window, cx| {
        // The window may have closed with the menu open; nothing to do then.
        let _ = this.update(cx, |app, cx| action(app, window, cx));
    })
}

/// A small rounded count, as on the sidebar items.
pub(super) fn count_badge(count: impl ToString, tone: u32, wash: u32) -> Div {
    div()
        .px_1p5()
        .min_w(px(18.))
        .h(px(18.))
        .flex()
        .items_center()
        .justify_center()
        .rounded_full()
        .bg(hex(wash))
        .text_color(hex(tone))
        .text_size(px(11.))
        .font_weight(FontWeight::MEDIUM)
        .child(count.to_string())
}

impl StudioApp {
    pub(super) fn render_error_banner(
        &self,
        message: String,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        // Worker errors can carry a whole Python traceback; the first lines say enough.
        let short: String = message.lines().take(4).collect::<Vec<_>>().join("\n");

        h_flex()
            .flex_shrink_0()
            .items_start()
            .px_4()
            .py_2p5()
            .gap_3()
            .bg(hex(DANGER_WASH))
            .border_b_1()
            .border_color(hex(0xfecdca))
            .text_color(hex(DANGER))
            .text_sm()
            .child(
                div()
                    .pt(px(2.))
                    .child(Icon::new(IconName::TriangleAlert).size(px(16.))),
            )
            .child(div().flex_1().min_w_0().line_clamp(4).child(short))
            .child(
                icon_button("dismiss-error", IconName::X, true)
                    .text_color(hex(DANGER))
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.error_message = None;
                        cx.notify();
                    })),
            )
    }
}
