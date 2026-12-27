//! BE-43: in-app notifications and SMS.

use async_trait::async_trait;
use laravel::container::singleton;

use super::Canned;

/// Never put a diagnosis, exercise, result, password or code in either text.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Notice {
    /// Such as `roadmap.approved`, so the app can open the right screen.
    pub kind: &'static str,
    pub title: String,
    pub body: String,
}

#[async_trait]
pub trait Notices: Send + Sync {
    /// Notifies one account inside the app, once the caller's transaction commits.
    async fn notify(&self, account_id: i64, notice: Notice) -> laravel::Result<()>;

    /// Sends an SMS, once the caller's transaction commits. The text may hold a link or a code, but neither is logged.
    async fn send_sms(&self, phone: &str, text: &str) -> laravel::Result<()>;
}

/// Sends nothing and remembers everything.
#[derive(Default)]
pub struct FakeNotices {
    pub notified: Canned<Vec<(i64, Notice)>>,
    pub sms: Canned<Vec<(String, String)>>,
}

#[async_trait]
impl Notices for FakeNotices {
    async fn notify(&self, account_id: i64, notice: Notice) -> laravel::Result<()> {
        self.notified.record((account_id, notice));
        Ok(())
    }

    async fn send_sms(&self, phone: &str, text: &str) -> laravel::Result<()> {
        self.sms.record((phone.to_owned(), text.to_owned()));
        Ok(())
    }
}

#[singleton(as = dyn Notices)]
async fn notices() -> laravel::Result<FakeNotices> {
    super::fake("notices")
}
