//! BE-29: cancelling what is already booked, when an episode stops or somebody leaves.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[async_trait]
pub trait Bookings: Send + Sync {
    /// Cancels every visit and session of the episode that hasn't started, frees the slots and returns how many.
    /// Joins the caller's transaction.
    async fn cancel_upcoming(&self, episode_id: Uuid, reason: &str) -> laravel::Result<u64>;
}

/// Has nothing to cancel, and remembers which episodes were asked for.
#[derive(Default)]
pub struct FakeBookings {
    pub cancelled: Canned<Vec<Uuid>>,
}

#[async_trait]
impl Bookings for FakeBookings {
    async fn cancel_upcoming(&self, episode_id: Uuid, _reason: &str) -> laravel::Result<u64> {
        self.cancelled.record(episode_id);
        Ok(0)
    }
}

#[singleton(as = dyn Bookings)]
async fn bookings() -> laravel::Result<FakeBookings> {
    super::fake("bookings")
}
