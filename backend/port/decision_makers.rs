//! BE-13: who may decide about a patient's treatment.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum DecisionMaker {
    #[default]
    Patient,
    Representative(Uuid),
    /// A relative who signs until a doctor has assessed the patient's capacity.
    TemporarySigner,
    /// The patient can't decide and has no representative.
    DepartmentHead,
}

#[async_trait]
pub trait DecisionMakers: Send + Sync {
    async fn for_patient(&self, patient_id: Uuid) -> laravel::Result<DecisionMaker>;
}

/// Every patient decides for themselves until a test says otherwise.
#[derive(Default)]
pub struct FakeDecisionMakers {
    pub decision_maker: Canned<DecisionMaker>,
}

#[async_trait]
impl DecisionMakers for FakeDecisionMakers {
    async fn for_patient(&self, _patient_id: Uuid) -> laravel::Result<DecisionMaker> {
        Ok(self.decision_maker.get())
    }
}

#[singleton(as = dyn DecisionMakers)]
async fn decision_makers() -> laravel::Result<FakeDecisionMakers> {
    super::fake("decision_makers")
}
