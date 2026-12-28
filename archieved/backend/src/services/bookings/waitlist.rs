use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use laravel::validation::invalid;
use serde::Serialize;

use crate::models::{Account, BookingKind, CallTaskKind, Patient, SlotWaitlistEntry, TreatmentEpisode};
use crate::port::shifts::Shifts;
use crate::services::call_tasks::{self, Subject};
use crate::services::care_access::Actor;
use crate::services::people::{PatientRef, People};
use crate::services::{cases, client_requests, clinic_time};

#[laravel::input]
#[validate(authenticated)]
pub struct NewEntry {
    pub client_key: Uuid,
    pub patient_id: Uuid,
    pub kind: BookingKind,
    pub wanted_from: Date,
    pub wanted_until: Date,
}

#[derive(Serialize)]
pub struct EntryView {
    id: Uuid,
    patient: PatientRef,
    kind: BookingKind,
    wanted_from: Date,
    wanted_until: Date,
    created_at: Timestamp,
}

pub async fn views(entries: Vec<SlotWaitlistEntry>) -> laravel::Result<Vec<EntryView>> {
    let people = People::load([], entries.iter().map(|it| it.patient_id)).await?;

    entries
        .into_iter()
        .map(|entry| {
            Ok(EntryView {
                patient: people.patient(entry.patient_id)?,
                id: entry.id,
                kind: entry.kind,
                wanted_from: entry.wanted_from,
                wanted_until: entry.wanted_until,
                created_at: entry.created_at,
            })
        })
        .collect()
}

/// Everybody still waiting for a day that isn't over, first come first.
pub async fn open() -> laravel::Result<Vec<SlotWaitlistEntry>> {
    SlotWaitlistEntry::query()
        .filter(SlotWaitlistEntry::ended_at.is_null())
        .filter(SlotWaitlistEntry::wanted_until.ge(clinic_time::today()))
        .order_by(SlotWaitlistEntry::created_at.asc())
        .get()
        .await
}

pub async fn join(
    account: &Account,
    actor: Actor,
    patient: &Patient,
    input: NewEntry,
) -> laravel::Result<SlotWaitlistEntry> {
    if input.wanted_until < input.wanted_from || input.wanted_until < clinic_time::today() {
        invalid!(wanted_until => "Choose a last day that isn't over, after the first one.");
    }

    let id = client_requests::once(account, input.client_key, "slot_waitlist.join", async || {
        let entry = create!(SlotWaitlistEntry {
            patient_id: patient.id,
            kind: input.kind,
            wanted_from: input.wanted_from,
            wanted_until: input.wanted_until,
            created_by: account.id,
        })
        .await?;
        log(account, actor, "SLOT_WAITLIST_JOINED", &entry).await?;

        Ok(entry.id)
    })
    .await?;

    SlotWaitlistEntry::find_or_fail(id).await
}

pub async fn leave(account: &Account, actor: Actor, mut entry: SlotWaitlistEntry) -> laravel::Result<()> {
    if entry.ended_at.is_some() {
        return Ok(());
    }

    db::transaction(async |_| {
        update!(entry {
            ended_at: laravel::now(),
        })
        .await?;
        log(account, actor, "SLOT_WAITLIST_LEFT", &entry).await
    })
    .await
}

/// A booking left its slot: the reception phones whoever waits for that day with the same doctor or therapist, in
/// order. Nobody is phoned when the slot went away with its shift.
pub(super) async fn slot_is_free(
    kind: BookingKind,
    staff_id: i64,
    starts_at: Timestamp,
    left_by: Uuid,
) -> laravel::Result<()> {
    let is_usable = starts_at > laravel::now().timestamp()
        && laravel::resolve::<dyn Shifts>()
            .await?
            .is_working(staff_id, starts_at)
            .await?;
    if !is_usable {
        return Ok(());
    }

    let episodes = match kind {
        BookingKind::Visit => cases::ids_as_doctor(staff_id).await?,
        BookingKind::TherapySession => cases::ids_as_therapist(staff_id).await?,
    };
    let patients = TreatmentEpisode::query()
        .filter(TreatmentEpisode::id.is_in(episodes))
        .pluck(TreatmentEpisode::patient_id)
        .await?;
    let day = clinic_time::date_of(starts_at);
    for entry in open().await? {
        let is_theirs = entry.kind == kind && entry.patient_id != left_by && patients.contains(&entry.patient_id);
        if is_theirs && entry.wanted_from <= day && day <= entry.wanted_until {
            call_tasks::add(entry.patient_id, CallTaskKind::SlotFree, Subject::default()).await?;
        }
    }

    Ok(())
}

async fn log(account: &Account, actor: Actor, action: &str, entry: &SlotWaitlistEntry) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(entry.patient_id)
        .entity("slot_waitlist_entry", entry.id)
        .record()
        .await
}
