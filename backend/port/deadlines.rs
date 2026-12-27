//! BE-44: when a deadline falls, given the days the clinic is closed.
//!
//! Deadlines in hours, such as the 72 hours after a data breach, never stretch, so they don't need this port.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::time::ToSpan;
use laravel::time::civil::Date;

/// Who set the deadline, which decides the days it skips.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum SetBy {
    /// Skips every day the clinic is closed.
    Clinic,
    /// Skips the weekly days off and public holidays, but not a day the clinic closed by its own choice.
    Law,
}

#[async_trait]
pub trait Deadlines: Send + Sync {
    /// The last day of a deadline of `days` working days. The first one counted is the next working day after `from`; a
    /// day the clinic opens for half counts as one.
    async fn after_working_days(&self, from: Date, days: i32, set_by: SetBy) -> laravel::Result<Date>;

    /// The last day of a deadline of `days` consecutive days. One that ends on a skipped day moves to the next working
    /// day.
    async fn after_days(&self, from: Date, days: i32, set_by: SetBy) -> laravel::Result<Date>;
}

/// A clinic that never closes.
#[derive(Default)]
pub struct FakeDeadlines;

#[async_trait]
impl Deadlines for FakeDeadlines {
    async fn after_working_days(&self, from: Date, days: i32, set_by: SetBy) -> laravel::Result<Date> {
        self.after_days(from, days, set_by).await
    }

    async fn after_days(&self, from: Date, days: i32, _set_by: SetBy) -> laravel::Result<Date> {
        Ok(from.saturating_add(days.days()))
    }
}

#[singleton(as = dyn Deadlines)]
async fn deadlines() -> laravel::Result<FakeDeadlines> {
    super::fake("deadlines")
}
