//! BE-38: what a patient lets each relative see.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

/// The groups the SRS calls G1 to G5.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum CaregiverGroup {
    Schedule,
    Roadmap,
    Progress,
    Record,
    AskAi,
}

#[async_trait]
pub trait Caregivers: Send + Sync {
    /// Whether this caregiver has an active link with the patient that includes the group.
    /// Read it on each request and don't cache it: patients expect a change to work at once.
    async fn may_see(&self, account_id: i64, patient_id: Uuid, group: CaregiverGroup) -> laravel::Result<bool>;

    /// The caregivers to notify about something in this group.
    async fn who_may_see(&self, patient_id: Uuid, group: CaregiverGroup) -> laravel::Result<Vec<i64>>;
}

/// No caregiver sees anything until a test says so.
#[derive(Default)]
pub struct FakeCaregivers {
    pub granted: Canned<Vec<(i64, Uuid, CaregiverGroup)>>,
}

#[async_trait]
impl Caregivers for FakeCaregivers {
    async fn may_see(&self, account_id: i64, patient_id: Uuid, group: CaregiverGroup) -> laravel::Result<bool> {
        Ok(self.granted.get().contains(&(account_id, patient_id, group)))
    }

    async fn who_may_see(&self, patient_id: Uuid, group: CaregiverGroup) -> laravel::Result<Vec<i64>> {
        Ok(self
            .granted
            .get()
            .into_iter()
            .filter(|(_, patient, granted)| *patient == patient_id && *granted == group)
            .map(|(account, _, _)| account)
            .collect())
    }
}

#[singleton(as = dyn Caregivers)]
async fn caregivers() -> laravel::Result<FakeCaregivers> {
    super::fake("caregivers")
}
