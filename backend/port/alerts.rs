//! BE-33: alerts about symptoms, and the exercises they lock.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;
use laravel::time::Timestamp;

use super::Canned;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum AlertSource {
    Home,
    Chatbot,
    ClinicSession,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct NewAlert {
    pub patient_id: Uuid,
    pub source: AlertSource,
    /// Codes from the approved table of stop signs; the table decides the severity, not the caller.
    pub symptom_codes: Vec<String>,
    /// When it happened, which may be long before the server heard of it.
    pub occurred_at: Timestamp,
}

#[async_trait]
pub trait Alerts: Send + Sync {
    /// Raises an alert, or adds to the patient's open one, and locks the exercises. Returns the alert's id.
    /// Must work even when the log can't be written.
    async fn raise(&self, alert: NewAlert) -> laravel::Result<Uuid>;

    /// Whether this roadmap item is locked now, by an alert or by a lock on every exercise.
    async fn is_locked(&self, roadmap_item_id: Uuid) -> laravel::Result<bool>;
}

/// Remembers alerts, and locks only what a test lists.
#[derive(Default)]
pub struct FakeAlerts {
    pub raised: Canned<Vec<NewAlert>>,
    pub locked_items: Canned<Vec<Uuid>>,
}

#[async_trait]
impl Alerts for FakeAlerts {
    async fn raise(&self, alert: NewAlert) -> laravel::Result<Uuid> {
        self.raised.record(alert);
        Ok(laravel::str::uuid7())
    }

    async fn is_locked(&self, roadmap_item_id: Uuid) -> laravel::Result<bool> {
        Ok(self.locked_items.get().contains(&roadmap_item_id))
    }
}

#[singleton(as = dyn Alerts)]
async fn alerts() -> laravel::Result<FakeAlerts> {
    super::fake("alerts")
}
