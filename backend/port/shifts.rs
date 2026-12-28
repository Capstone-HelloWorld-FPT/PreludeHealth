//! BE-08: confirmed shifts and their free slots.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use super::Canned;
use crate::services::clinic_time;
use crate::services::refusal::Refusal;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct HeldSlot {
    pub shift_id: Uuid,
    pub account_id: i64,
    pub starts_at: Timestamp,
    pub ends_at: Timestamp,
}

/// A slot somebody may still book.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct FreeSlot {
    pub slot: HeldSlot,
    pub places: i64,
}

/// A visit or session takes a place in its shift unless it is cancelled, so cancelling one frees the place by itself.
#[async_trait]
pub trait Shifts: Send + Sync {
    /// Finds the slot of a confirmed shift and keeps others from booking it until the caller's transaction ends, so
    /// call it inside the transaction that stores the booking. Refuses with `slot_full` or `shift_not_confirmed`.
    async fn hold_slot(&self, shift_id: Uuid, starts_at: Timestamp) -> laravel::Result<HeldSlot>;

    /// Whether this doctor or therapist is in a confirmed shift at `at`.
    async fn is_working(&self, account_id: i64, at: Timestamp) -> laravel::Result<bool>;

    /// Whether this person has a confirmed shift from `monday` to the Sunday after it.
    async fn has_shift_in_week(&self, account_id: i64, monday: Date) -> laravel::Result<bool>;

    /// The first `limit` free slots of this person's confirmed shifts from now on, earliest first.
    async fn next_free_slots(&self, account_id: i64, limit: usize) -> laravel::Result<Vec<FreeSlot>>;
}

/// Has no shifts until a test adds slots. Holding a slot doesn't use it up.
#[derive(Default)]
pub struct FakeShifts {
    pub free_slots: Canned<Vec<HeldSlot>>,
}

#[async_trait]
impl Shifts for FakeShifts {
    async fn hold_slot(&self, shift_id: Uuid, starts_at: Timestamp) -> laravel::Result<HeldSlot> {
        let slot = self
            .free_slots
            .get()
            .into_iter()
            .find(|slot| slot.shift_id == shift_id && slot.starts_at == starts_at);

        slot.ok_or_else(|| Refusal::new("slot_full", "This slot is taken.").into())
    }

    async fn is_working(&self, account_id: i64, at: Timestamp) -> laravel::Result<bool> {
        Ok(self
            .free_slots
            .get()
            .iter()
            .any(|slot| slot.account_id == account_id && slot.starts_at <= at && at < slot.ends_at))
    }

    async fn has_shift_in_week(&self, account_id: i64, monday: Date) -> laravel::Result<bool> {
        let week = monday..monday.plus(7.days());

        Ok(self
            .free_slots
            .get()
            .iter()
            .any(|slot| slot.account_id == account_id && week.contains(&clinic_time::date_of(slot.starts_at))))
    }

    async fn next_free_slots(&self, account_id: i64, limit: usize) -> laravel::Result<Vec<FreeSlot>> {
        let now = laravel::now().timestamp();
        let mut slots = self.free_slots.get();
        slots.retain(|slot| slot.account_id == account_id && slot.starts_at > now);
        slots.sort_by_key(|slot| slot.starts_at);

        Ok(slots
            .into_iter()
            .take(limit)
            .map(|slot| FreeSlot { slot, places: 1 })
            .collect())
    }
}

#[singleton(as = dyn Shifts)]
async fn shifts() -> laravel::Result<FakeShifts> {
    super::fake("shifts")
}
