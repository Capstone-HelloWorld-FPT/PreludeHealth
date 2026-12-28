//! Roadmaps after they are drafted: approval, changes of the patient's condition, and what other flows may read.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use crate::models::{RoadmapItem, RoadmapVersion, RoadmapVersionStatus};
use crate::port::roadmaps::{ApprovedRoadmap, RoadmapExercise, Roadmaps};

pub mod approval;
pub mod changes;
pub mod comparison;
pub mod reminders;
pub mod view;

pub async fn approved_version(episode_id: Uuid) -> laravel::Result<Option<RoadmapVersion>> {
    RoadmapVersion::query()
        .filter(RoadmapVersion::episode_id.eq(episode_id))
        .filter(RoadmapVersion::status.eq(RoadmapVersionStatus::Approved))
        .first()
        .await
}

pub struct StoredRoadmaps;

#[async_trait]
impl Roadmaps for StoredRoadmaps {
    async fn approved(&self, episode_id: Uuid) -> laravel::Result<Option<ApprovedRoadmap>> {
        let Some(version) = approved_version(episode_id).await? else {
            return Ok(None);
        };
        let items = RoadmapItem::query()
            .filter(RoadmapItem::roadmap_version_id.eq(version.id))
            .order_by(RoadmapItem::sort_order.asc())
            .get()
            .await?;
        let limits = view::Limits::of(&version, &items).await?;

        Ok(Some(ApprovedRoadmap {
            version_id: version.id,
            episode_id,
            is_paused: version.paused_at.is_some(),
            exercises: items
                .into_iter()
                .filter_map(|item| {
                    Some(RoadmapExercise {
                        item_id: item.id,
                        technique_id: item.technique_id?,
                        is_home: limits.allow_at_home(&item),
                        is_locked: limits.locked.contains(&item.id),
                        dose: item.dose.unwrap_or_default(),
                    })
                })
                .collect(),
        }))
    }

    async fn pause(&self, episode_id: Uuid, reason: &str) -> laravel::Result<()> {
        changes::pause_episode(episode_id, reason).await
    }

    async fn ask_for_review(&self, episode_id: Uuid, reason: &str) -> laravel::Result<()> {
        changes::ask_for_review(episode_id, reason).await
    }

    async fn recheck(&self, episode_id: Uuid) -> laravel::Result<()> {
        changes::recheck(episode_id).await
    }
}

#[singleton(as = dyn Roadmaps)]
async fn roadmaps() -> laravel::Result<StoredRoadmaps> {
    Ok(StoredRoadmaps)
}
