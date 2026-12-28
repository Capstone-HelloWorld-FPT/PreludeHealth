//! BE-29: cancelling what is already booked, when an episode stops or somebody leaves.

use async_trait::async_trait;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;

use super::Canned;
use crate::models::BookingKind;

/// A booking that no longer fits its shift. `AffectedBooking` in `contract/schedule.json` shows it with names.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct AffectedBooking {
    pub kind: BookingKind,
    pub id: Uuid,
    pub patient_id: Uuid,
    pub starts_at: Timestamp,
    /// Who could take it at that time: doctors in a confirmed shift, or therapists with the same skill.
    pub possible_covers: Vec<i64>,
}

#[async_trait]
pub trait Bookings: Send + Sync {
    /// Cancels every visit and session of the episode that hasn't started, frees the slots and returns how many.
    /// Tells the staff but not the patient's side: only the caller knows why the episode stops, and whether anybody
    /// should be told. Joins the caller's transaction.
    async fn cancel_upcoming(&self, episode_id: Uuid, reason: &str) -> laravel::Result<u64>;

    /// The bookings of a shift that fall outside its new hours; pass the same time twice when the shift goes away.
    /// Changing a shift never cancels them.
    async fn affected_by(
        &self,
        shift_id: Uuid,
        starts_at: Timestamp,
        ends_at: Timestamp,
    ) -> laravel::Result<Vec<AffectedBooking>>;

    /// The clinic closes on a day it had shifts: the reception phones everybody booked in this one to find another
    /// time. Joins the caller's transaction.
    async fn ask_to_rebook(&self, shift_id: Uuid) -> laravel::Result<()>;

    /// Call it when a doctor's shift is confirmed: visits planned for that week can now get a time. Joins the caller's
    /// transaction.
    async fn shift_confirmed(&self, doctor_id: i64, work_date: Date) -> laravel::Result<()>;
}

/// Has nothing to cancel, and remembers which episodes were asked for.
#[derive(Default)]
pub struct FakeBookings {
    pub cancelled: Canned<Vec<Uuid>>,
    pub affected: Canned<Vec<AffectedBooking>>,
    pub to_rebook: Canned<Vec<Uuid>>,
    pub confirmed: Canned<Vec<(i64, Date)>>,
}

#[async_trait]
impl Bookings for FakeBookings {
    async fn cancel_upcoming(&self, episode_id: Uuid, _reason: &str) -> laravel::Result<u64> {
        self.cancelled.record(episode_id);
        Ok(0)
    }

    async fn affected_by(
        &self,
        _shift_id: Uuid,
        _starts_at: Timestamp,
        _ends_at: Timestamp,
    ) -> laravel::Result<Vec<AffectedBooking>> {
        Ok(self.affected.get())
    }

    async fn ask_to_rebook(&self, shift_id: Uuid) -> laravel::Result<()> {
        self.to_rebook.record(shift_id);
        Ok(())
    }

    async fn shift_confirmed(&self, doctor_id: i64, work_date: Date) -> laravel::Result<()> {
        self.confirmed.record((doctor_id, work_date));
        Ok(())
    }
}
