//! Visual identity shared with the web frontend (`frontend/src/styles.css`):
//! Inter, navy ink on white, cool rules, cobalt for actions and teal for
//! progress. Block colors follow the layout palette so the PDF overlay
//! and the Markdown review read as one system.

use std::borrow::Cow;

use gpui_kit::assets::{Assets, icon_assets};
use gpui_kit::component::{Theme, ThemeMode};
use gpui_kit::*;

pub const PAPER: u32 = 0xffffff;
pub const INK: u32 = 0x0a1f44;
pub const GRAPHITE: u32 = 0x4a5568;
pub const RULE: u32 = 0xdfe4ee;
pub const CITE: u32 = 0x1e4bff;
pub const CITE_WASH: u32 = 0xedf2ff;
pub const SPARK: u32 = 0x14a39a;
pub const SIDEBAR: u32 = 0xf7f9fc;
pub const SECONDARY: u32 = 0xf1f3f5;
pub const CANVAS: u32 = 0xe9edf3;
// `--destructive`, and it at 10% on white.
pub const DANGER: u32 = 0xe7000b;
pub const DANGER_WASH: u32 = 0xfde6e7;
pub const WARNING: u32 = 0xb54708;
pub const WARNING_WASH: u32 = 0xfffaeb;

pub fn hex(color: u32) -> Hsla {
    rgb(color).into()
}

pub fn hex_a(color: u32, alpha: f32) -> Hsla {
    let mut hsla: Hsla = rgb(color).into();
    hsla.a = alpha;
    hsla
}

/// `color-mix(in srgb, color 65%, black)`, the "strong" trace tone of the MinerU webui.
fn darken(color: u32, factor: f32) -> Hsla {
    let c = rgb(color);
    Rgba {
        r: c.r * factor,
        g: c.g * factor,
        b: c.b * factor,
        a: 1.0,
    }
    .into()
}

#[derive(Clone, Copy)]
pub struct BlockKind {
    pub label: &'static str,
    color: u32,
}

impl BlockKind {
    pub fn strong(self) -> Hsla {
        darken(self.color, 0.65)
    }

    pub fn line(self) -> Hsla {
        hex_a(self.color, 0.55)
    }

    pub fn wash(self, alpha: f32) -> Hsla {
        hex_a(self.color, alpha)
    }
}

pub fn block_kind(block_type: &str) -> BlockKind {
    let (label, color) = match block_type {
        "title" | "doc_title" | "paragraph_title" => ("Tiêu đề", 0x2563eb),
        "table" => ("Bảng", 0xd97706),
        "image" => ("Hình ảnh", 0x9333ea),
        "equation" => ("Công thức", 0xe11d48),
        "list" => ("Danh sách", 0x0d9488),
        _ => ("Văn bản", 0x16a34a),
    };
    BlockKind { label, color }
}

icon_assets!(
    ExtraIcons,
    [
        ScanText, Layers, FileDown, ListChecks, Sparkles, Pencil, ZoomIn, ZoomOut, RotateCcw, Link,
        Zap, FileUp, CheckCheck, X, Cpu, LogIn, LogOut, CircleUser,
    ]
);

/// Component icons, the extra Lucide icons above, and the Prelude logo.
pub struct AppAssets;

impl AssetSource for AppAssets {
    fn load(&self, path: &str) -> Result<Option<Cow<'static, [u8]>>> {
        let brand: Option<&'static [u8]> = match path {
            "brand/stride.svg" => Some(include_bytes!("../assets/brand/stride.svg")),
            "brand/wordmark.svg" => Some(include_bytes!("../assets/brand/wordmark.svg")),
            _ => None,
        };
        if let Some(bytes) = brand {
            return Ok(Some(Cow::Borrowed(bytes)));
        }
        if let Some(bytes) = ExtraIcons.load(path)? {
            return Ok(Some(bytes));
        }
        Assets.load(path)
    }

    fn list(&self, path: &str) -> Result<Vec<SharedString>> {
        let mut paths = ExtraIcons.list(path)?;
        paths.extend(Assets.list(path)?);
        Ok(paths)
    }
}

pub fn install(cx: &mut App) {
    cx.text_system()
        .add_fonts(vec![
            Cow::Borrowed(include_bytes!("../assets/fonts/Inter-Regular.ttf")),
            Cow::Borrowed(include_bytes!("../assets/fonts/Inter-Medium.ttf")),
            Cow::Borrowed(include_bytes!("../assets/fonts/Inter-SemiBold.ttf")),
            Cow::Borrowed(include_bytes!("../assets/fonts/Inter-Bold.ttf")),
        ])
        .expect("bundled Inter fonts are valid");

    // The frontend has no dark theme yet; follow it rather than the OS.
    Theme::change(ThemeMode::Light, None, cx);
    Theme::update(cx, |t| {
        t.font_family = "Inter".into();
        t.font_size = px(14.);
        // The kit rounds popups and inputs with `radius`: the frontend's rounded-2xl.
        // It caps menu items at 8px by itself, next to the frontend's rounded-xl.
        t.radius = px(10.8);
        t.radius_lg = px(11.);

        t.background = hex(PAPER);
        t.foreground = hex(INK);
        t.border = hex(RULE);
        t.input = hex(RULE);
        t.ring = hex(CITE);
        t.caret = hex(INK);
        t.selection = hex_a(CITE, 0.18);

        t.primary = hex(INK);
        // `hover:bg-primary/80`, on white.
        t.primary_hover = hex(0x3b4c69);
        t.primary_active = hex(0x06142e);
        t.primary_foreground = hex(PAPER);
        t.button_primary = t.primary;
        t.button_primary_hover = t.primary_hover;
        t.button_primary_active = t.primary_active;
        t.button_primary_foreground = t.primary_foreground;

        t.secondary = hex(SECONDARY);
        t.secondary_hover = hex(0xe5e8ec);
        t.secondary_active = hex(0xdfe3e8);
        t.secondary_foreground = hex(INK);
        t.button_secondary = t.secondary;
        t.button_secondary_hover = t.secondary_hover;
        t.button_secondary_active = t.secondary_active;
        t.button_secondary_foreground = t.secondary_foreground;

        t.muted = hex(SECONDARY);
        t.muted_foreground = hex(GRAPHITE);
        t.accent = hex(CITE_WASH);
        t.accent_foreground = hex(CITE);
        t.popover = hex(PAPER);
        t.popover_foreground = hex(INK);
        t.link = hex(CITE);
        t.link_hover = hex(CITE);
        t.link_active = hex(CITE);

        t.sidebar = hex(SIDEBAR);
        t.sidebar_foreground = hex(INK);
        t.sidebar_border = hex(RULE);
        t.sidebar_accent = hex(CITE_WASH);
        t.sidebar_accent_foreground = hex(INK);
        t.sidebar_primary = hex(INK);
        t.sidebar_primary_foreground = hex(PAPER);

        t.tab_bar = hex(PAPER);
        t.tab = hex(PAPER);
        t.tab_active = hex(PAPER);
        t.tab_foreground = hex(GRAPHITE);
        t.tab_active_foreground = hex(INK);

        t.list_hover = hex(SECONDARY);
        t.list_active = hex(CITE_WASH);
        t.list_active_border = hex(CITE);
        t.progress_bar = hex(SPARK);
        t.success = hex(SPARK);
        t.success_foreground = hex(PAPER);
        t.danger = hex(DANGER);
        t.danger_foreground = hex(PAPER);
    });
}
