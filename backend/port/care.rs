//! BE-17: who treats a patient right now, which decides whose records they may open.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Relation {
    MainDoctor,
    /// Only for the visit they cover.
    CoveringDoctor,
    /// Holds an open alert for this patient.
    DutyDoctor,
    Therapist,
    /// Only for the session they cover.
    CoveringTherapist,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct OpenEpisode {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub main_doctor_id: i64,
}

#[async_trait]
pub trait Care: Send + Sync {
    /// Every relation this account has with the patient at this moment. Empty means no clinical access.
    /// Read it on each request and don't cache it: access ends the moment the relation does.
    async fn relations(&self, account_id: i64, patient_id: Uuid) -> laravel::Result<Vec<Relation>>;

    /// The patient's episode that isn't closed, if any.
    async fn open_episode(&self, patient_id: Uuid) -> laravel::Result<Option<OpenEpisode>>;
}

/// Nobody treats anybody until a test says so.
#[derive(Default)]
pub struct FakeCare {
    pub relations: Canned<Vec<(i64, Uuid, Relation)>>,
    pub open_episodes: Canned<Vec<OpenEpisode>>,
}

#[async_trait]
impl Care for FakeCare {
    async fn relations(&self, account_id: i64, patient_id: Uuid) -> laravel::Result<Vec<Relation>> {
        Ok(self
            .relations
            .get()
            .into_iter()
            .filter(|(account, patient, _)| *account == account_id && *patient == patient_id)
            .map(|(_, _, relation)| relation)
            .collect())
    }

    async fn open_episode(&self, patient_id: Uuid) -> laravel::Result<Option<OpenEpisode>> {
        Ok(self
            .open_episodes
            .get()
            .into_iter()
            .find(|episode| episode.patient_id == patient_id))
    }
}

#[singleton(as = dyn Care)]
async fn care() -> laravel::Result<FakeCare> {
    super::fake("care")
}
