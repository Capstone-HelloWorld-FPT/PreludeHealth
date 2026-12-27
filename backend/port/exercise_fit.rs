//! BE-21: which exercises suit a patient, given one examination.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum FitGroup {
    Suitable,
    Caution,
    MissingData,
    NotYet,
    Locked,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct ExerciseFit {
    pub technique_id: Uuid,
    pub group: FitGroup,
    /// Why it isn't simply suitable.
    pub reasons: Vec<String>,
}

#[async_trait]
pub trait ExerciseFits: Send + Sync {
    /// Every technique in use, each in exactly one group. Fixed rules decide it, never the AI.
    async fn for_examination(&self, examination_id: Uuid) -> laravel::Result<Vec<ExerciseFit>>;
}

/// No exercise suits anybody until a test says so.
#[derive(Default)]
pub struct FakeExerciseFits {
    pub fits: Canned<Vec<ExerciseFit>>,
}

#[async_trait]
impl ExerciseFits for FakeExerciseFits {
    async fn for_examination(&self, _examination_id: Uuid) -> laravel::Result<Vec<ExerciseFit>> {
        Ok(self.fits.get())
    }
}

#[singleton(as = dyn ExerciseFits)]
async fn exercise_fits() -> laravel::Result<FakeExerciseFits> {
    super::fake("exercise_fit")
}
