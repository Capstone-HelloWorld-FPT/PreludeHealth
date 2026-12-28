use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use crate::models::{Account, AccountStatus, Patient, TherapistSkill, TherapyOrder};
use crate::port::shifts::{FreeSlot, Shifts};
use crate::services::people::AccountRef;
use crate::services::refusal::Refusal;

/// Enough to choose from on one screen; the full calendar is `GET /api/slots`.
const SLOTS_SHOWN: usize = 5;

#[derive(Serialize)]
pub struct Candidate {
    therapist: AccountRef,
    next_slots: Vec<SlotView>,
}

#[derive(Serialize)]
pub struct SlotView {
    shift_id: Uuid,
    staff: AccountRef,
    starts_at: Timestamp,
    ends_at: Timestamp,
    free_places: i64,
}

impl SlotView {
    pub fn new(free: FreeSlot, staff: AccountRef) -> Self {
        Self {
            shift_id: free.slot.shift_id,
            staff,
            starts_at: free.slot.starts_at,
            ends_at: free.slot.ends_at,
            free_places: free.places,
        }
    }
}

/// Therapists with the skill and a free slot in a confirmed shift, the preferred one first. Never the patient.
pub async fn for_order(order: &TherapyOrder, patient: &Patient) -> laravel::Result<Vec<Candidate>> {
    let skilled = TherapistSkill::query()
        .filter(TherapistSkill::skill.eq(order.skill))
        .select_column(TherapistSkill::therapist_id);
    let mut therapists = Account::query()
        .filter(Account::id.is_in(skilled) & Account::status.eq(AccountStatus::Active))
        .order_by(Account::id.asc())
        .get()
        .await?;
    therapists.retain(|it| patient.account_id != Some(it.id));
    therapists.sort_by_key(|it| order.preferred_therapist_id != Some(it.id));

    let shifts = laravel::resolve::<dyn Shifts>().await?;
    let mut candidates = Vec::new();
    for therapist in therapists {
        let slots = shifts.next_free_slots(therapist.id, SLOTS_SHOWN).await?;
        if slots.is_empty() {
            continue;
        }

        let therapist = AccountRef::from(&therapist);
        candidates.push(Candidate {
            next_slots: slots
                .into_iter()
                .map(|slot| SlotView::new(slot, therapist.clone()))
                .collect(),
            therapist,
        });
    }

    Ok(candidates)
}

/// The same conditions for one therapist somebody chose.
pub async fn require(order: &TherapyOrder, patient: &Patient, therapist_id: i64) -> laravel::Result<()> {
    let has_skill = TherapistSkill::query()
        .filter(TherapistSkill::therapist_id.eq(therapist_id) & TherapistSkill::skill.eq(order.skill))
        .exists()
        .await?;
    let is_active = Account::find(therapist_id)
        .await?
        .is_some_and(|it| it.status == AccountStatus::Active);
    if !has_skill || !is_active || patient.account_id == Some(therapist_id) {
        invalid!(therapist_id => "This therapist can't take this order.");
    }

    let slots = laravel::resolve::<dyn Shifts>()
        .await?
        .next_free_slots(therapist_id, 1)
        .await?;
    if slots.is_empty() {
        return Err(Refusal::new(
            "shift_not_confirmed",
            "This therapist has no free slot in a confirmed shift.",
        )
        .into());
    }

    Ok(())
}
