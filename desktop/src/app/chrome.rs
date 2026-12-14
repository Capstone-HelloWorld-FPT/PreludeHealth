//! App-specific pieces the panes share: menu items bound to the app, and the
//! error banner. The design system itself is `crate::ui`.

use gpui_kit::assets::IconName;
use gpui_kit::component::menu::PopupMenuItem;
use gpui_kit::*;

use super::StudioApp;
use crate::ui;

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

impl StudioApp {
    pub(super) fn render_error_banner(
        &self,
        message: String,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let short = readable_error(&message);
        let this = cx.entity().downgrade();

        div().flex_shrink_0().w_full().px_3().pt_3().child(
            ui::alert("error-banner", short, IconName::TriangleAlert, true)
                .title("Chưa làm được")
                .on_close(move |_, _, cx| {
                    let _ = this.update(cx, |app, cx| {
                        app.error_message = None;
                        cx.notify();
                    });
                }),
        )
    }
}

/// Worker errors can carry a whole Python traceback, whose last line says what
/// went wrong; other messages are written for the reader and kept.
fn readable_error(message: &str) -> String {
    let mut lines = message.lines().filter(|line| !line.trim().is_empty());
    match message.find("Traceback (most recent call last)") {
        Some(at) => {
            let summary = message[..at].trim();
            let cause = lines.next_back().unwrap_or_default().trim();
            format!("{summary}\n{cause}").trim().to_owned()
        }
        None => lines.take(4).collect::<Vec<_>>().join("\n"),
    }
}

#[cfg(test)]
mod tests {
    use super::readable_error;

    #[test]
    fn a_traceback_shrinks_to_its_cause() {
        let raw = "OCR thất bại.\nTraceback (most recent call last):\n  File \"a.py\"\nMemoryError: hết bộ nhớ\n";
        assert_eq!(
            readable_error(raw),
            "OCR thất bại.\nMemoryError: hết bộ nhớ"
        );
        assert_eq!(
            readable_error("Không lưu được file."),
            "Không lưu được file."
        );
    }
}
