use serde::Serialize;

use super::approved_version;
use crate::models::{RoadmapItem, RoadmapVersion};

/// The names of the exercises that differ between a version and the one in use.
#[derive(Default, Serialize)]
pub struct Changes {
    added: Vec<String>,
    removed: Vec<String>,
    changed: Vec<String>,
}

pub async fn with_running(version: &RoadmapVersion) -> laravel::Result<Changes> {
    let running = match approved_version(version.episode_id).await? {
        Some(running) if running.id == version.id => return Ok(Changes::default()),
        Some(running) => items_of(&running).await?,
        None => Vec::new(),
    };
    let new = items_of(version).await?;

    let mut changes = Changes::default();
    for item in &new {
        match running.iter().find(|it| it.technique_id == item.technique_id) {
            None => changes.added.push(item.title.clone()),
            Some(before) if differs(before, item) => changes.changed.push(item.title.clone()),
            Some(_) => {}
        }
    }
    changes.removed = running
        .into_iter()
        .filter(|it| !new.iter().any(|item| item.technique_id == it.technique_id))
        .map(|it| it.title)
        .collect();

    Ok(changes)
}

async fn items_of(version: &RoadmapVersion) -> laravel::Result<Vec<RoadmapItem>> {
    RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(version.id))
        .order_by(RoadmapItem::sort_order.asc())
        .get()
        .await
}

/// Whether anything the patient or the therapist must know about changed. The order alone doesn't count.
fn differs(before: &RoadmapItem, after: &RoadmapItem) -> bool {
    before.dose != after.dose
        || before.frequency != after.frequency
        || before.stop_signs != after.stop_signs
        || before.safety_note != after.safety_note
        || before.is_home != after.is_home
        || before.home_days != after.home_days
        || before.home_times_per_day != after.home_times_per_day
        || before.home_support != after.home_support
        || before.home_stop_when != after.home_stop_when
}
