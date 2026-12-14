//! The account entry in the sidebar, and what it starts.

use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

use gpui_kit::assets::IconName;
use gpui_kit::component::Icon;
use gpui_kit::component::sidebar::SidebarMenuItem;
use gpui_kit::*;

use super::StudioApp;
use crate::account::{self, SignIn, User};

pub(super) enum Account {
    Restoring,
    SignedOut,
    /// Set the flag to stop waiting for the browser.
    SigningIn(Arc<AtomicBool>),
    SignedIn(User),
}

impl StudioApp {
    /// Signs back in quietly: without a connection the extractor still works, so only say so.
    pub(super) fn restore_account(&mut self, cx: &mut Context<Self>) {
        self.account = Account::Restoring;
        cx.spawn(async move |this, cx| {
            let restored = cx
                .background_executor()
                .spawn(async move { account::restore() })
                .await;
            let _ = this.update(cx, |app, cx| {
                app.account = match restored {
                    Ok(Some(user)) => {
                        app.load_library(cx);
                        Account::SignedIn(user)
                    }
                    Ok(None) => Account::SignedOut,
                    Err(err) => {
                        app.error_message = Some(err);
                        Account::SignedOut
                    }
                };
                cx.notify();
            });
        })
        .detach();
    }

    fn sign_in(&mut self, cx: &mut Context<Self>) {
        let sign_in = match SignIn::start() {
            Ok(sign_in) => sign_in,
            Err(err) => {
                self.error_message = Some(err);
                cx.notify();
                return;
            }
        };
        let cancelled = Arc::new(AtomicBool::new(false));
        self.account = Account::SigningIn(cancelled.clone());
        self.error_message = None;
        cx.open_url(&sign_in.url);
        cx.notify();

        cx.spawn(async move |this, cx| {
            let finished = cx
                .background_executor()
                .spawn(async move { sign_in.finish(&cancelled) })
                .await;
            let _ = this.update(cx, |app, cx| {
                match finished {
                    Ok(Some(user)) => {
                        app.account = Account::SignedIn(user);
                        app.load_library(cx);
                    }
                    // Cancelled: whoever did it has already set what comes next.
                    Ok(None) => {}
                    Err(err) => {
                        app.account = Account::SignedOut;
                        app.error_message = Some(err);
                    }
                }
                cx.notify();
            });
        })
        .detach();
    }

    pub(super) fn sign_out(&mut self, cx: &mut Context<Self>) {
        self.account = Account::SignedOut;
        self.library.clear();
        cx.notify();
        cx.spawn(async move |this, cx| {
            let signed_out = cx
                .background_executor()
                .spawn(async move { account::sign_out() })
                .await;
            if let Err(err) = signed_out {
                let _ = this.update(cx, |app, cx| {
                    app.error_message = Some(err);
                    cx.notify();
                });
            }
        })
        .detach();
    }

    pub(super) fn account_item(&self, cx: &mut Context<Self>) -> SidebarMenuItem {
        match &self.account {
            Account::Restoring => {
                SidebarMenuItem::new("Đang đăng nhập…").icon(Icon::new(IconName::LoaderCircle))
            }
            Account::SignedOut => SidebarMenuItem::new("Đăng nhập")
                .icon(Icon::new(IconName::LogIn))
                .on_click(cx.listener(|this, _, _, cx| this.sign_in(cx))),
            Account::SigningIn(_) => SidebarMenuItem::new("Chờ trình duyệt… (hủy)")
                .icon(Icon::new(IconName::LoaderCircle))
                .on_click(cx.listener(|this, _, _, cx| {
                    if let Account::SigningIn(cancelled) = &this.account {
                        cancelled.store(true, Ordering::Relaxed);
                        this.account = Account::SignedOut;
                        cx.notify();
                    }
                })),
            Account::SignedIn(user) => {
                let name = user.full_name.trim();
                let name = if name.is_empty() { &user.email } else { name };
                SidebarMenuItem::new(name.to_owned()).icon(Icon::new(IconName::CircleUser))
            }
        }
    }
}
