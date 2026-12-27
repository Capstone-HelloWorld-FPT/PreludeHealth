//! BE-12: the five purposes a patient agrees to, one by one.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

/// The SRS numbers these 1, 2, 3, 5 and 6; purpose 4 doesn't exist.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Purpose {
    AppAccount,
    AiChat,
    ShareWithCaregivers,
    AiExerciseSuggestions,
    ExerciseVideo,
}

#[async_trait]
pub trait Consents: Send + Sync {
    /// Whether the patient's latest answer for this purpose is yes. No answer is a no.
    async fn allows(&self, patient_id: Uuid, purpose: Purpose) -> laravel::Result<bool>;
}

/// Nobody agreed to anything until a test says so.
#[derive(Default)]
pub struct FakeConsents {
    pub agreed: Canned<Vec<(Uuid, Purpose)>>,
}

#[async_trait]
impl Consents for FakeConsents {
    async fn allows(&self, patient_id: Uuid, purpose: Purpose) -> laravel::Result<bool> {
        Ok(self.agreed.get().contains(&(patient_id, purpose)))
    }
}

#[singleton(as = dyn Consents)]
async fn consents() -> laravel::Result<FakeConsents> {
    super::fake("consents")
}
