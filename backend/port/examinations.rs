//! BE-20: the latest examination of an episode, as the roadmap flow needs it.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[derive(Clone, Debug, PartialEq, Eq)]
#[allow(
    clippy::struct_excessive_bools,
    reason = "each is a separate question the doctor answers"
)]
pub struct LatestExamination {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub is_stroke: bool,
    pub is_new_stroke_suspected: bool,
    pub is_stage_confirmed: bool,
    /// The doctor recorded that the patient is stable enough for outpatient treatment.
    pub is_outpatient_fit: bool,
}

#[async_trait]
pub trait Examinations: Send + Sync {
    async fn latest(&self, episode_id: Uuid) -> laravel::Result<Option<LatestExamination>>;
}

/// Nobody was examined until a test says so.
#[derive(Default)]
pub struct FakeExaminations {
    pub latest: Canned<Vec<LatestExamination>>,
}

#[async_trait]
impl Examinations for FakeExaminations {
    async fn latest(&self, episode_id: Uuid) -> laravel::Result<Option<LatestExamination>> {
        Ok(self
            .latest
            .get()
            .into_iter()
            .rfind(|examination| examination.episode_id == episode_id))
    }
}

#[singleton(as = dyn Examinations)]
async fn examinations() -> laravel::Result<FakeExaminations> {
    super::fake("examinations")
}
