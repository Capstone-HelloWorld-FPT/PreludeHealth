//! Tells people that something happened, inside the app and by SMS.

use std::future::{Future, ready};

use async_trait::async_trait;
use laravel::container::{Container, singleton};
use laravel::db;
use laravel::foundation::ServiceProvider;
use laravel::model::create;
use laravel::prelude::*;

use crate::config::sms::{SmsConfig, SmsDriver};
use crate::models::{Notification, TestMessage};
use crate::port::notices::{Notice, Notices};

/// How long the test inbox keeps a message, as long as the longest-lived link in one.
const INBOX_HOURS: i64 = 24;

pub struct ClinicNotices;

#[singleton(as = dyn Notices)]
async fn notices() -> laravel::Result<ClinicNotices> {
    Ok(ClinicNotices)
}

#[async_trait]
impl Notices for ClinicNotices {
    async fn notify(&self, account_id: i64, notice: Notice) -> laravel::Result<()> {
        // Written in the caller's transaction, so nobody sees it before the change it is about...
        create!(Notification {
            account_id,
            kind: notice.kind,
            title: notice.title,
            body: notice.body,
            sent_at: laravel::now(),
        })
        .await?;

        Ok(())
    }

    /// shortcut: a message is lost if the process stops right after the commit; queue it once a real provider,
    /// which can be slow or down, replaces the inbox.
    async fn send_sms(&self, phone: &str, text: &str) -> laravel::Result<()> {
        let (phone, text) = (phone.to_owned(), text.to_owned());

        db::after_commit(async move || {
            // The change is saved by now, so a failure is only logged. Neither the number nor the text may be...
            if let Err(error) = deliver(phone, text).await {
                tracing::error!(%error, "An SMS couldn't be sent");
            }

            Ok(())
        })
        .await
    }
}

async fn deliver(phone: String, text: String) -> laravel::Result<()> {
    match laravel::config().section::<SmsConfig>().driver {
        SmsDriver::None => tracing::error!("An SMS wasn't sent, because no provider is set up"),
        SmsDriver::Inbox => {
            let expired = laravel::now().minus(INBOX_HOURS.hours()).timestamp();
            db::query!("DELETE FROM test_messages WHERE sent_at < {expired}")
                .delete()
                .await?;
            create!(TestMessage {
                phone,
                text,
                sent_at: laravel::now()
            })
            .await?;
        }
    }

    Ok(())
}

#[derive(Debug, thiserror::Error)]
#[error(
    "SMS_DRIVER=inbox shows everyone's codes to anyone, so it only runs where APP_ENV is local, testing or staging"
)]
pub struct UnsafeInbox;

/// Stops the application from starting for real people with the test inbox on.
pub struct RefuseInboxInProduction;

impl ServiceProvider for RefuseInboxInProduction {
    fn boot(&self, _: &Container) -> impl Future<Output = laravel::Result<()>> + Send {
        let config = laravel::config();
        let is_safe = config.section::<SmsConfig>().is_safe_in(&config.app.env);

        ready(if is_safe { Ok(()) } else { Err(UnsafeInbox.into()) })
    }
}
