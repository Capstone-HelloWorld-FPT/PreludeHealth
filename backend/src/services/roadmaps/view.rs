//! Roadmaps as `port/contract/roadmaps.json` shows them.

use std::collections::{HashMap, HashSet};

use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;

use crate::models::{
    Citation, DocumentSection, ExerciseLock, ItemGroup, ItemOrigin, RoadmapItem, RoadmapVersion, RoadmapVersionStatus,
};
use crate::port::alerts::Alerts;
use crate::port::settings::Settings;
use crate::services::people::{AccountRef, People};
use crate::services::skills::Skill;

#[derive(Serialize)]
pub struct RoadmapView {
    pub id: Uuid,
    pub episode_id: Uuid,
    pub version_no: i32,
    pub status: RoadmapVersionStatus,
    pub source: String,
    pub based_on_version_id: Option<Uuid>,
    pub examination_id: Uuid,
    pub items: Vec<ItemView>,
    pub needs_review_at: Option<Timestamp>,
    pub paused_at: Option<Timestamp>,
    pub pause_reason: Option<String>,
    pub created_at: Timestamp,
    pub approved_by: Option<AccountRef>,
    pub approved_at: Option<Timestamp>,
}

#[derive(Serialize)]
pub struct ItemView {
    pub id: Uuid,
    pub technique_id: Uuid,
    pub name: String,
    pub skill: Skill,
    pub position: i32,
    pub group: ItemGroup,
    pub origin: ItemOrigin,
    pub dose: Option<String>,
    pub frequency: Option<String>,
    pub stop_signs: Option<String>,
    pub safety_note: Option<String>,
    pub is_home: bool,
    pub home_days: Vec<u8>,
    pub home_times_per_day: Option<i16>,
    pub is_locked: bool,
    pub citations: Vec<CitationView>,
    pub home_support: Option<String>,
    pub home_stop_when: Option<String>,
}

#[derive(Serialize)]
pub struct CitationView {
    pub section_id: Uuid,
    pub document_title: String,
    pub section_no: Option<String>,
    pub quote: String,
    pub page: Option<i32>,
}

pub async fn one(mut version: RoadmapVersion) -> laravel::Result<RoadmapView> {
    // The database keeps microseconds, so a version just changed would show other times than the next read...
    version.refresh().await?;

    many(vec![version]).await?.pop().or_abort(404)
}

pub async fn many(versions: Vec<RoadmapVersion>) -> laravel::Result<Vec<RoadmapView>> {
    let people = People::load(versions.iter().filter_map(|it| it.approved_by), []).await?;
    let mut views = Vec::with_capacity(versions.len());

    for version in versions {
        views.push(RoadmapView {
            items: items(&version).await?,
            approved_by: people.optional_account(version.approved_by)?,
            id: version.id,
            episode_id: version.episode_id,
            version_no: version.version_no,
            status: version.status,
            source: version.source,
            based_on_version_id: version.based_on_version_id,
            examination_id: version.clinical_record_id,
            needs_review_at: version.needs_review_at,
            paused_at: version.paused_at,
            pause_reason: version.pause_reason,
            created_at: version.created_at,
            approved_at: version.approved_at,
        });
    }

    Ok(views)
}

async fn items(version: &RoadmapVersion) -> laravel::Result<Vec<ItemView>> {
    let items = RoadmapItem::query()
        .filter(RoadmapItem::roadmap_version_id.eq(version.id))
        .with(RoadmapItem::technique)
        .order_by(RoadmapItem::sort_order.asc())
        .get()
        .await?;
    let mut citations: HashMap<Uuid, Vec<CitationView>> = HashMap::new();
    for citation in Citation::query()
        .filter(Citation::roadmap_item_id.is_in(items.iter().map(|it| it.id).collect::<Vec<_>>()))
        .with(Citation::section.with(DocumentSection::document))
        .get()
        .await?
    {
        let Some(item_id) = citation.roadmap_item_id else {
            continue;
        };
        citations.entry(item_id).or_default().push(CitationView {
            section_id: citation.section_id,
            document_title: citation.section.document.title.clone(),
            section_no: citation.section.section_no.clone(),
            page: citation.page,
            quote: citation.quote,
        });
    }
    let limits = Limits::of(version, &items).await?;

    items
        .into_iter()
        .map(|item| {
            let technique = item.technique.as_ref().or_abort(404)?;

            Ok(ItemView {
                technique_id: technique.id,
                skill: technique.skill.into(),
                is_home: limits.allow_at_home(&item),
                is_locked: limits.locked.contains(&item.id),
                home_days: home_days(&item),
                citations: citations.remove(&item.id).unwrap_or_default(),
                group: item.fit_group.unwrap_or(ItemGroup::Caution),
                origin: item.origin.unwrap_or(ItemOrigin::Doctor),
                id: item.id,
                name: item.title,
                position: item.sort_order,
                dose: item.dose,
                frequency: item.frequency,
                stop_signs: item.stop_signs,
                safety_note: item.safety_note,
                home_times_per_day: item.home_times_per_day,
                home_support: item.home_support,
                home_stop_when: item.home_stop_when,
            })
        })
        .collect()
}

/// The days of the week the doctor chose, from 1 for Monday to 7 for Sunday.
pub fn home_days(item: &RoadmapItem) -> Vec<u8> {
    let days = item.home_days.as_deref().unwrap_or_default();

    days.split(',').filter_map(|day| day.parse().ok()).collect()
}

/// What stops exercises of a version right now.
pub struct Limits {
    pub locked: HashSet<Uuid>,
    not_at_home: HashSet<Uuid>,
    is_caution_allowed_at_home: bool,
}

impl Limits {
    pub async fn of(version: &RoadmapVersion, items: &[RoadmapItem]) -> laravel::Result<Self> {
        let mut limits = Self {
            locked: HashSet::new(),
            not_at_home: HashSet::new(),
            is_caution_allowed_at_home: true,
        };
        // A draft isn't done by anybody, so it shows what the doctor entered...
        if version.status != RoadmapVersionStatus::Approved {
            return Ok(limits);
        }

        limits.is_caution_allowed_at_home = laravel::resolve::<dyn Settings>()
            .await?
            .choices()
            .await?
            .caution_exercises_at_home;
        for lock in ExerciseLock::query()
            .filter(ExerciseLock::roadmap_item_id.is_in(items.iter().map(|it| it.id).collect::<Vec<_>>()))
            .filter(ExerciseLock::unlocked_at.is_null())
            .get()
            .await?
        {
            let Some(item_id) = lock.roadmap_item_id else { continue };
            if lock.is_home_only {
                limits.not_at_home.insert(item_id);
            } else {
                limits.locked.insert(item_id);
            }
        }
        let alerts = laravel::resolve::<dyn Alerts>().await?;
        for item in items {
            if alerts.is_locked(item.id).await? {
                limits.locked.insert(item.id);
            }
        }

        Ok(limits)
    }

    pub fn allow_at_home(&self, item: &RoadmapItem) -> bool {
        item.is_home
            && !self.not_at_home.contains(&item.id)
            && (self.is_caution_allowed_at_home || item.fit_group != Some(ItemGroup::Caution))
    }
}
