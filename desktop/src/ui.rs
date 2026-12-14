//! The frontend's design system on gpui-kit: one function per component of
//! `frontend/src/components/ui`, so a screen never restyles a kit component
//! itself. Colors and radii are the theme's (`theme.rs`, after `styles.css`);
//! what the theme cannot say (heights, paddings, fills) is said here.

use gpui_kit::assets::IconName;
use gpui_kit::base::{Disableable, TextView, TextViewStyle};
use gpui_kit::component::alert::Alert;
use gpui_kit::component::button::{Button, ButtonRounded, ButtonVariants};
use gpui_kit::component::empty::{
    Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyMediaVariant, EmptyTitle,
};
use gpui_kit::component::menu::{PopupMenu, PopupMenuItem};
use gpui_kit::component::progress::Progress;
use gpui_kit::component::spinner::Spinner;
use gpui_kit::component::tag::Tag;
use gpui_kit::component::toolbar::Toolbar;
use gpui_kit::component::{Icon, Side, Sizable, Size};
use gpui_kit::*;

use crate::theme::{
    CITE, CITE_WASH, DANGER, DANGER_WASH, GRAPHITE, INK, PAPER, RULE, SECONDARY, SIDEBAR, hex,
    hex_a,
};

/// The row atop each pane, as above the frontend's management tables. Add
/// controls with `content`, which keeps their own variant.
pub fn toolbar(id: &'static str) -> Toolbar {
    Toolbar::new(id)
        .with_size(Size::Medium)
        .h(px(48.))
        .px_3()
        .py_0()
        .gap_2()
        .bg(hex(PAPER))
        .border_b_1()
        .border_color(hex(RULE))
}

/// `Button`, default size: 32px high, rounded-2xl, medium weight. Pick a
/// variant on it as usual.
pub fn button(id: impl Into<ElementId>) -> Button {
    Button::new(id)
        .rounded(ButtonRounded::Size(px(10.8)))
        .h(px(32.))
        .px_3()
        .font_weight(FontWeight::MEDIUM)
}

/// `Button`, size `sm`: 28px high.
pub fn small_button(id: impl Into<ElementId>) -> Button {
    button(id).h(px(28.))
}

/// `Button`, size `icon`: a 32px square.
pub fn icon_button(id: impl Into<ElementId>, icon: IconName) -> Button {
    Button::new(id)
        .rounded(ButtonRounded::Size(px(10.8)))
        .size(px(32.))
        .icon(Icon::new(icon))
}

/// A ghost icon button that can be off, such as page arrows.
pub fn ghost_icon_button(id: impl Into<ElementId>, icon: IconName, enabled: bool) -> Button {
    icon_button(id, icon).ghost().disabled(!enabled)
}

/// `DropdownMenu`: the check mark sits at the end of the row.
pub fn menu(menu: PopupMenu) -> PopupMenu {
    menu.check_side(Side::Right)
}

/// `DropdownMenuLabel`: small and muted, above the items it names.
pub fn menu_label(text: impl Into<SharedString>) -> PopupMenuItem {
    let text = text.into();
    PopupMenuItem::element(move |_, _| div().text_xs().child(text.clone())).disabled(true)
}

/// `Input` and `Textarea`: a soft fill and no border until focused.
pub fn filled<T: Styled>(field: T) -> T {
    field.bg(hex_a(RULE, 0.5)).border_color(transparent_black())
}

#[derive(Clone, Copy)]
pub enum BadgeVariant {
    Secondary,
    Destructive,
    /// Cobalt on its wash, for the one that is current.
    Accent,
}

/// `Badge`: a 20px pill.
pub fn badge(text: impl ToString, variant: BadgeVariant) -> Tag {
    let (fill, ink) = match variant {
        BadgeVariant::Secondary => (SECONDARY, INK),
        BadgeVariant::Destructive => (DANGER_WASH, DANGER),
        BadgeVariant::Accent => (CITE_WASH, CITE),
    };
    Tag::custom(hex(fill), hex(ink), transparent_black())
        .rounded(px(10.))
        .h(px(20.))
        .min_w(px(20.))
        .justify_center()
        .px_2()
        .py_0()
        .font_weight(FontWeight::MEDIUM)
        .child(text.to_string())
}

/// `Alert`: a white card with a rule; `destructive` colors its text.
pub fn alert(
    id: impl Into<ElementId>,
    message: impl Into<SharedString>,
    icon: IconName,
    destructive: bool,
) -> Alert {
    let message: SharedString = message.into();
    let alert = if destructive {
        Alert::error(id, message)
    } else {
        Alert::new(id, message)
    };
    alert
        .icon(Icon::new(icon))
        .bg(hex(PAPER))
        .border_color(hex(RULE))
}

/// `Spinner`: the turning loader.
pub fn spinner(size: f32) -> Spinner {
    Spinner::new()
        .icon(Icon::new(IconName::LoaderCircle))
        .color(hex(CITE))
        .with_size(Size::Size(px(size)))
}

/// A thin bar; `fraction` runs from 0 to 1.
pub fn progress(id: impl Into<ElementId>, fraction: f32, color: u32) -> Progress {
    Progress::new(id)
        .value(fraction * 100.)
        .color(hex(color))
        .with_size(Size::XSmall)
}

/// `Empty`: an icon, a title and a line about what would be here. Add actions
/// with `content`.
pub fn empty(icon: IconName, title: &'static str, description: &'static str) -> Empty {
    Empty::new().header(
        EmptyHeader::new()
            .media(
                EmptyMedia::new()
                    .with_variant(EmptyMediaVariant::Icon)
                    .child(Icon::new(icon)),
            )
            .title(EmptyTitle::new().child(title))
            .description(EmptyDescription::new().child(description)),
    )
}

/// Inter's tallest Vietnamese capitals (Ổ, Ồ: a mark stacked on a mark) leave
/// a line box below 1.483 times the font size, and whatever clips at its top
/// cuts the tone mark off, turning one word into another.
const HEADING_LINE_HEIGHT: f32 = 1.5;

/// Body text is read line by line against the source page, so it gets more air
/// than the kit's 1.6.
const BODY_LINE_HEIGHT: f32 = 1.8;

/// Every rendered Markdown, the extracted text under review included. The
/// kit's own headings are tighter than Vietnamese allows.
pub fn markdown(id: impl Into<ElementId>, text: impl Into<SharedString>) -> TextView {
    let table = StyleRefinement::default().rounded(px(8.4));
    let table_head = StyleRefinement::default()
        .bg(hex(SIDEBAR))
        .text_color(hex(GRAPHITE));
    let style = TextViewStyle::default()
        .with_foreground(hex(INK))
        .with_paragraph_gap(rems(1.1))
        .with_muted_foreground(hex(GRAPHITE))
        .with_link(hex(CITE))
        .with_link_hover(hex(CITE))
        .with_selection(hex_a(CITE, 0.18))
        .with_code_background(hex(SECONDARY))
        .with_border(hex(RULE))
        .with_inline_code(HighlightStyle {
            background_color: Some(hex(CITE_WASH)),
            ..HighlightStyle::default()
        })
        .with_code_block(table.clone())
        .with_table(table)
        .with_table_head(table_head)
        .with_table_row_hover(hex(SECONDARY))
        .with_heading(|_| StyleRefinement::default().line_height(relative(HEADING_LINE_HEIGHT)));
    TextView::markdown(id, text)
        .style(style)
        .line_height(relative(BODY_LINE_HEIGHT))
}
