//! Guards and helps across the app: asking before work is lost, keyboard
//! shortcuts, and the page that lists them.

use gpui_kit::component::WindowExt;
use gpui_kit::component::button::ButtonVariant;
use gpui_kit::component::dialog::DialogButtonProps;
use gpui_kit::component::input::InputEvent;
use gpui_kit::component::input::TextareaState;
use gpui_kit::*;

use super::StudioApp;
use crate::models::ReviewBlock;

actions!(
    studio,
    [OpenPdf, SaveMarkdown, PreviousPage, NextPage, CancelEdit]
);

const CONTEXT: &str = "Studio";

pub(super) fn bind_keys(cx: &mut App) {
    cx.bind_keys([
        KeyBinding::new("ctrl-o", OpenPdf, Some(CONTEXT)),
        KeyBinding::new("ctrl-s", SaveMarkdown, Some(CONTEXT)),
        KeyBinding::new("alt-left", PreviousPage, Some(CONTEXT)),
        KeyBinding::new("alt-right", NextPage, Some(CONTEXT)),
        KeyBinding::new("escape", CancelEdit, Some(CONTEXT)),
    ]);
}

/// Whether a reviewer has worked on the block, so losing it loses their work.
fn touched(block: &ReviewBlock) -> bool {
    block.reviewed
        || block.excluded
        || (!block.raw_markdown.is_empty() && block.markdown != block.raw_markdown)
}

/// Asks before `proceed`, which cannot be undone. The safe answer is the plain
/// button and Escape.
fn confirm(
    title: &'static str,
    description: String,
    proceed_label: &'static str,
    window: &mut Window,
    cx: &mut Context<StudioApp>,
    proceed: impl Fn(&mut StudioApp, &mut Window, &mut Context<StudioApp>) + 'static,
) {
    let this = cx.entity().downgrade();
    let proceed = std::rc::Rc::new(proceed);
    window.open_alert_dialog(cx, move |dialog, _, _| {
        let (this, proceed) = (this.clone(), proceed.clone());
        dialog
            .title(title)
            .description(description.clone())
            .button_props(
                DialogButtonProps::default()
                    .ok_text(proceed_label)
                    .ok_variant(ButtonVariant::Danger)
                    .cancel_text("Quay lại")
                    .show_cancel(true),
            )
            .on_ok(move |_, window, cx| {
                // The window may be gone; then there is nothing left to do.
                let _ = this.update(cx, |app, cx| proceed(app, window, cx));
                true
            })
    });
}

impl StudioApp {
    /// Text typed into the open editor and not saved yet.
    fn editor_changed(&self, cx: &App) -> bool {
        let Some(id) = &self.doc.editing_block_id else {
            return false;
        };
        let typed = self.block_editor.read(cx).value();
        self.doc
            .blocks
            .iter()
            .any(|block| &block.id == id && block.markdown != typed.as_ref())
    }

    /// What opening something else, or closing, would throw away.
    fn at_risk(&self, cx: &App) -> Option<String> {
        let unsent = self.unsent_blocks();
        if unsent > 0 {
            Some(format!("{unsent} khối chưa gửi lên bản nháp chung sẽ mất."))
        } else if self.editor_changed(cx) {
            Some("Phần bạn đang sửa chưa lưu sẽ mất.".to_owned())
        } else {
            None
        }
    }

    /// Runs `proceed`, which replaces the open document, once nothing is lost
    /// by it or the reviewer has said so.
    pub(super) fn leave_document(
        &mut self,
        window: &mut Window,
        cx: &mut Context<Self>,
        proceed: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) {
        match self.at_risk(cx) {
            Some(risk) => confirm(
                "Rời tài liệu này?",
                risk,
                "Bỏ và tiếp tục",
                window,
                cx,
                proceed,
            ),
            None => proceed(self, window, cx),
        }
    }

    /// Extraction replaces every block that isn't in the shared draft.
    pub(super) fn request_parse(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let worked_on = self
            .doc
            .blocks
            .iter()
            .filter(|b| b.lock_version.is_none() && touched(b))
            .count();
        if worked_on == 0 && !self.editor_changed(cx) {
            self.run_parse(cx);
            return;
        }
        confirm(
            "Trích xuất lại?",
            format!(
                "Kết quả mới thay thế mọi khối chưa gửi, kể cả {worked_on} khối bạn đã duyệt, sửa \
                 hoặc bỏ qua."
            ),
            "Thay thế",
            window,
            cx,
            |app, _, cx| app.run_parse(cx),
        );
    }

    pub(super) fn request_reparse_page(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let page = self.doc.current_page;
        let worked_on = self
            .doc
            .blocks
            .iter()
            .filter(|b| b.page == page && b.lock_version.is_none() && touched(b))
            .count();
        if worked_on == 0 {
            self.reparse_current_page_deform(cx);
            return;
        }
        confirm(
            "Trích xuất lại trang này?",
            format!("{worked_on} khối bạn đã duyệt, sửa hoặc bỏ qua ở trang {page} sẽ mất."),
            "Thay thế",
            window,
            cx,
            |app, _, cx| app.reparse_current_page_deform(cx),
        );
    }

    /// Runs `proceed`, which closes the editor, asking first if text was typed.
    pub(super) fn leave_editor(
        &mut self,
        window: &mut Window,
        cx: &mut Context<Self>,
        proceed: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) {
        if self.editor_changed(cx) {
            confirm(
                "Bỏ phần đang sửa?",
                "Nội dung bạn vừa gõ chưa được lưu.".to_owned(),
                "Bỏ thay đổi",
                window,
                cx,
                proceed,
            );
        } else {
            proceed(self, window, cx);
        }
    }

    pub(super) fn request_cancel_edit(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        if self.doc.editing_block_id.is_some() {
            self.leave_editor(window, cx, |app, window, cx| {
                app.cancel_editing_block(cx);
                app.focus.focus(window, cx);
            });
        }
    }

    /// Whether the window may close now; if not, asks and closes it on a yes.
    pub(super) fn may_close(&mut self, window: &mut Window, cx: &mut Context<Self>) -> bool {
        let Some(risk) = self.at_risk(cx) else {
            return true;
        };
        confirm(
            "Đóng Prelude Studio?",
            risk,
            "Đóng",
            window,
            cx,
            |_, window, _| window.remove_window(),
        );
        false
    }

    /// Ctrl+Enter in the block editor saves it.
    pub(super) fn on_editor_input(
        &mut self,
        _: &Entity<TextareaState>,
        event: &InputEvent,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        if matches!(
            event,
            InputEvent::PressEnter {
                secondary: true,
                ..
            }
        ) {
            self.commit_editing_block(cx);
            self.focus.focus(window, cx);
        }
    }

    pub(super) fn show_help(window: &mut Window, cx: &mut App) {
        window.open_alert_dialog(cx, |dialog, _, _| {
            dialog
                .title("Cách dùng và phím tắt")
                .description(
                    div()
                        .flex()
                        .flex_col()
                        .gap_2()
                        .pt_2()
                        .line_height(relative(1.7))
                        .children([
                            "1. Mở PDF, chọn trang rồi bấm Trích xuất.",
                            "2. Đối chiếu từng khối với trang PDF: sửa, duyệt hoặc bỏ qua.",
                            "3. Bấm Tải lên để đưa tài liệu lên web.",
                            "Ctrl+O mở PDF · Ctrl+S lưu Markdown",
                            "Alt+← / Alt+→ trang trước, trang sau",
                            "Ctrl+Enter lưu khối đang sửa · Esc hủy sửa",
                        ]),
                )
                .button_props(DialogButtonProps::default().ok_text("Đã hiểu"))
        });
    }
}

#[cfg(test)]
mod tests {
    use super::touched;
    use crate::models::ReviewBlock;

    #[test]
    fn only_a_reviewers_work_counts() {
        let extracted = ReviewBlock {
            id: "a".to_owned(),
            page: 1,
            index: 0,
            block_type: "text".to_owned(),
            bbox: [0.; 4],
            markdown: "đọc được".to_owned(),
            raw_markdown: "đọc được".to_owned(),
            excluded: false,
            reviewed: false,
            continues_previous: None,
            lock_version: None,
        };
        assert!(!touched(&extracted));
        for worked in [
            ReviewBlock {
                reviewed: true,
                ..extracted.clone()
            },
            ReviewBlock {
                excluded: true,
                ..extracted.clone()
            },
            ReviewBlock {
                markdown: "đã sửa".to_owned(),
                ..extracted.clone()
            },
        ] {
            assert!(touched(&worked));
        }
    }
}
