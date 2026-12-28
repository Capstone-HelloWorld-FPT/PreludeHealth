//! BE-03: numbers the clinic decides.

use std::collections::BTreeMap;

use async_trait::async_trait;
use laravel::container::singleton;

use super::Canned;
use crate::services::refusal::Refusal;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum TherapistAssigner {
    #[default]
    Receptionist,
    MainDoctor,
}

/// What the department head may switch. The defaults are in force until somebody saves another choice.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Choices {
    pub therapist_assigned_by: TherapistAssigner,
    /// Even when true, the main doctor enables each caution exercise. Contraindicated ones stay locked.
    pub caution_exercises_at_home: bool,
    pub discharge_paper_required: bool,
}

#[async_trait]
pub trait Settings: Send + Sync {
    /// The number in force for `key`. Refuses with `setting_missing` while nobody has saved one.
    async fn number(&self, key: &str) -> laravel::Result<i64>;

    async fn choices(&self) -> laravel::Result<Choices>;
}

/// Has no numbers until a test sets them, as in a new clinic.
#[derive(Default)]
pub struct FakeSettings {
    pub numbers: Canned<BTreeMap<String, i64>>,
    pub choices: Canned<Choices>,
}

#[async_trait]
impl Settings for FakeSettings {
    async fn number(&self, key: &str) -> laravel::Result<i64> {
        let number = self.numbers.get().get(key).copied();

        number.ok_or_else(|| Refusal::setting_missing(key).into())
    }

    async fn choices(&self) -> laravel::Result<Choices> {
        Ok(self.choices.get())
    }
}

#[singleton(as = dyn Settings)]
async fn settings() -> laravel::Result<FakeSettings> {
    super::fake("settings")
}
