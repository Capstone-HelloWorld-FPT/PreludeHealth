//! One patient's episode, and the people who treat them now.

use laravel::str::Uuid;

use crate::models::{Account, AssignRole, Assignment, Patient, TreatmentEpisode};
use crate::services::care_access::{self, Actor, Party};
use crate::services::refusal::Refusal;

pub struct Case {
    pub episode: TreatmentEpisode,
    pub patient: Patient,
}

impl Case {
    pub async fn load(episode_id: Uuid) -> laravel::Result<Self> {
        let episode = TreatmentEpisode::find_or_fail(episode_id).await?;
        let patient = Patient::find_or_fail(episode.patient_id).await?;

        Ok(Self { episode, patient })
    }

    /// What the account is to this patient, or a logged `403`.
    pub async fn require(&self, account: &Account, allowed: &[Party], entity: (&str, Uuid)) -> laravel::Result<Actor> {
        care_access::require(account, &self.patient, allowed, entity).await
    }

    /// The head may open every record, but each time is logged before anything is shown.
    pub async fn log_head_view(&self, account: &Account, actor: Actor) -> laravel::Result<()> {
        actor
            .entry(account, "ACCESS_GRANTED")
            .patient(self.patient.id)
            .episode(self.episode.id)
            .record()
            .await
    }

    /// Makes every change to this episode wait for the caller's transaction, and reads it again.
    pub async fn lock(&mut self) -> laravel::Result<()> {
        self.episode = TreatmentEpisode::query()
            .lock_for_update()
            .find_or_fail(self.episode.id)
            .await?;

        Ok(())
    }

    pub fn require_active(&self) -> laravel::Result<()> {
        if self.episode.is_active() {
            return Ok(());
        }

        Err(Refusal::new("wrong_state", "This episode isn't being treated now.").into())
    }

    pub async fn main_doctor_id(&self) -> laravel::Result<Option<i64>> {
        main_doctor_id(self.episode.id).await
    }

    pub async fn therapist_ids(&self) -> laravel::Result<Vec<i64>> {
        therapist_ids(self.episode.id).await
    }
}

pub async fn main_doctor_id(episode_id: Uuid) -> laravel::Result<Option<i64>> {
    let assignment = Assignment::query()
        .filter(Assignment::episode_id.eq(episode_id) & Assignment::ended_at.is_null())
        .filter(Assignment::doctor_id.is_not_null() & Assignment::assign_role.eq(AssignRole::Primary))
        .first()
        .await?;

    Ok(assignment.and_then(|it| it.doctor_id))
}

/// The therapists who treat the patient, without those who only score them.
pub async fn therapist_ids(episode_id: Uuid) -> laravel::Result<Vec<i64>> {
    let assignments = Assignment::query()
        .filter(Assignment::episode_id.eq(episode_id) & Assignment::ended_at.is_null())
        .filter(Assignment::therapist_id.is_not_null() & Assignment::is_assessment_only.eq(false))
        .get()
        .await?;

    Ok(assignments.into_iter().filter_map(|it| it.therapist_id).collect())
}

/// The open episodes this account is the main doctor of.
pub async fn ids_as_doctor(account_id: i64) -> laravel::Result<Vec<Uuid>> {
    Assignment::query()
        .filter(Assignment::doctor_id.eq(account_id) & Assignment::ended_at.is_null())
        .pluck(Assignment::episode_id)
        .await
}

/// The open episodes this account treats or scores as a therapist.
pub async fn ids_as_therapist(account_id: i64) -> laravel::Result<Vec<Uuid>> {
    Assignment::query()
        .filter(Assignment::therapist_id.eq(account_id) & Assignment::ended_at.is_null())
        .pluck(Assignment::episode_id)
        .await
}
