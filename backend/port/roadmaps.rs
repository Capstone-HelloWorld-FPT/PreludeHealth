//! BE-25: the approved roadmap, and stopping it when the patient's condition changes.

use async_trait::async_trait;
use laravel::str::Uuid;

use super::Canned;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct RoadmapExercise {
    pub item_id: Uuid,
    pub technique_id: Uuid,
    /// False too while a home-only stop is in force, or the head doesn't allow cautious exercises at home.
    pub is_home: bool,
    /// Not to be done anywhere now, by an alert or by the latest examination.
    pub is_locked: bool,
    /// The dose the doctor wrote; the system never fills it in.
    pub dose: String,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct ApprovedRoadmap {
    pub version_id: Uuid,
    pub episode_id: Uuid,
    pub is_paused: bool,
    pub exercises: Vec<RoadmapExercise>,
}

#[async_trait]
pub trait Roadmaps: Send + Sync {
    /// The version in use, paused or not. Never a draft.
    async fn approved(&self, episode_id: Uuid) -> laravel::Result<Option<ApprovedRoadmap>>;

    /// Stops every exercise of the episode and tells the main doctor. Does nothing without an approved roadmap.
    /// Joins the caller's transaction.
    async fn pause(&self, episode_id: Uuid, reason: &str) -> laravel::Result<()>;

    /// Asks the main doctor to look again; the roadmap stays in use. Joins the caller's transaction.
    async fn ask_for_review(&self, episode_id: Uuid, reason: &str) -> laravel::Result<()>;

    /// Call it after storing an examination version with another stage, score, affected side or finding, or with a
    /// suspected new stroke. Marks drafts outdated, locks what the patient may no longer do, and pauses everything on a
    /// suspected new stroke. Joins the caller's transaction.
    async fn recheck(&self, episode_id: Uuid) -> laravel::Result<()>;
}

/// No episode has a roadmap until a test adds one.
#[derive(Default)]
pub struct FakeRoadmaps {
    pub approved: Canned<Vec<ApprovedRoadmap>>,
    pub paused: Canned<Vec<Uuid>>,
    pub reviews: Canned<Vec<Uuid>>,
    pub rechecked: Canned<Vec<Uuid>>,
}

#[async_trait]
impl Roadmaps for FakeRoadmaps {
    async fn approved(&self, episode_id: Uuid) -> laravel::Result<Option<ApprovedRoadmap>> {
        let roadmap = self
            .approved
            .get()
            .into_iter()
            .find(|roadmap| roadmap.episode_id == episode_id);

        Ok(roadmap.map(|roadmap| ApprovedRoadmap {
            is_paused: roadmap.is_paused || self.paused.get().contains(&episode_id),
            ..roadmap
        }))
    }

    async fn pause(&self, episode_id: Uuid, _reason: &str) -> laravel::Result<()> {
        self.paused.record(episode_id);
        Ok(())
    }

    async fn ask_for_review(&self, episode_id: Uuid, _reason: &str) -> laravel::Result<()> {
        self.reviews.record(episode_id);
        Ok(())
    }

    async fn recheck(&self, episode_id: Uuid) -> laravel::Result<()> {
        self.rechecked.record(episode_id);
        Ok(())
    }
}
