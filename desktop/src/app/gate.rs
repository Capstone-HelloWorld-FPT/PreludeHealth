//! The sign-in screen. The Studio is for signed-in reviewers only, so it stands
//! in place of the workspace, shortcuts included, until there is a session.

use std::sync::atomic::Ordering;

use gpui_kit::assets::IconName;
use gpui_kit::component::button::ButtonVariants;
use gpui_kit::component::{Icon, v_flex};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;

use super::account::Account;
use super::{DocumentState, StudioApp};
use crate::theme::{GRAPHITE, INK, PAPER, RULE, SIDEBAR, hex};
use crate::ui;

impl StudioApp {
    pub(super) fn render_gate(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let card = v_flex()
            .w(px(380.))
            .p_8()
            .gap_4()
            .items_center()
            .text_center()
            .rounded(px(10.8))
            .bg(hex(PAPER))
            .border_1()
            .border_color(hex(RULE))
            .child(
                svg()
                    .path("brand/stride.svg")
                    .size(px(40.))
                    .text_color(hex(INK)),
            )
            .child(
                div()
                    .text_lg()
                    .font_weight(FontWeight::SEMIBOLD)
                    .child("Đăng nhập để dùng Prelude Studio"),
            )
            .child(
                div()
                    .text_sm()
                    .line_height(relative(1.7))
                    .text_color(hex(GRAPHITE))
                    .child(match self.account {
                        Account::Restoring => "Đang kiểm tra phiên đăng nhập…",
                        Account::SigningIn(_) => {
                            "Hoàn tất đăng nhập trên trình duyệt vừa mở, rồi quay lại đây."
                        }
                        _ => "Bạn đăng nhập trên trình duyệt bằng tài khoản Prelude.",
                    }),
            );

        let card = match &self.account {
            Account::Restoring => card.child(ui::spinner(20.)),
            Account::SigningIn(cancelled) => {
                let cancelled = cancelled.clone();
                card.child(ui::spinner(20.)).child(
                    ui::button("cancel-sign-in")
                        .ghost()
                        .label("Hủy")
                        .on_click(cx.listener(move |this, _, _, cx| {
                            cancelled.store(true, Ordering::Relaxed);
                            this.account = Account::SignedOut;
                            cx.notify();
                        })),
                )
            }
            _ => card
                .child(
                    ui::button("sign-in")
                        .primary()
                        .w_full()
                        .icon(Icon::new(IconName::LogIn))
                        .label("Đăng nhập")
                        .on_click(cx.listener(|this, _, _, cx| this.sign_in(cx))),
                )
                // A stored session that only failed for lack of a connection needs no browser.
                .when(self.error_message.is_some(), |card| {
                    card.child(
                        ui::button("retry-session")
                            .ghost()
                            .label("Thử lại")
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.error_message = None;
                                this.restore_account(cx);
                                cx.notify();
                            })),
                    )
                }),
        };

        v_flex()
            .size_full()
            .bg(hex(SIDEBAR))
            .text_color(hex(INK))
            .font_family("Inter")
            .text_size(px(14.))
            .when_some(self.error_message.clone(), |el, err| {
                el.child(self.render_error_banner(err, cx))
            })
            .child(
                v_flex()
                    .flex_1()
                    .items_center()
                    .justify_center()
                    .child(card),
            )
    }

    /// Signing out closes the document, so the next person doesn't find it.
    pub(super) fn request_sign_out(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        self.leave_document(window, cx, |app, _, cx| {
            app.cancel_parse(cx);
            app.doc = DocumentState::demo();
            app.trace_list.reset(0);
            app.status_message = None;
            app.error_message = None;
            app.sign_out(cx);
        });
    }

    /// Shows a failed request. An ended session goes back to the sign-in screen,
    /// keeping the document for after signing in again.
    pub(super) fn request_failed(&mut self, err: String) {
        if err == crate::account::SESSION_EXPIRED {
            self.account = Account::SignedOut;
        }
        self.error_message = Some(err);
    }
}
