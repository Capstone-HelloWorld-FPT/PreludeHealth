//! BE-24: whether the patient agreed to be treated by a roadmap.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[async_trait]
pub trait TreatmentConsents: Send + Sync {
    /// Whether the latest decision about this roadmap version is a yes. No session starts without it.
    async fn is_agreed(&self, roadmap_version_id: Uuid) -> laravel::Result<bool>;
}

/// Nobody agreed until a test says so.
#[derive(Default)]
pub struct FakeTreatmentConsents {
    pub agreed: Canned<Vec<Uuid>>,
}

#[async_trait]
impl TreatmentConsents for FakeTreatmentConsents {
    async fn is_agreed(&self, roadmap_version_id: Uuid) -> laravel::Result<bool> {
        Ok(self.agreed.get().contains(&roadmap_version_id))
    }
}

#[singleton(as = dyn TreatmentConsents)]
async fn treatment_consents() -> laravel::Result<FakeTreatmentConsents> {
    super::fake("treatment_consents")
}
