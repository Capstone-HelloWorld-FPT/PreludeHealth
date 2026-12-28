//! Reminders for work that waits on a doctor.

use laravel::time::civil::Date;

use crate::port::deadlines::{Deadlines, SetBy};
use crate::services::clinic_time;
use crate::services::settings::number_if_set;

/// How many reminders are due today for something that has waited since `from`: at most two, the second of which also
/// goes to the head. Without the clinic's number nobody is reminded.
pub async fn reminders_due(from: Date) -> laravel::Result<i16> {
    let Some(days) = number_if_set("pending_reminder_working_days").await? else {
        return Ok(0);
    };
    let days = i32::try_from(days)?;
    let deadlines = laravel::resolve::<dyn Deadlines>().await?;
    let today = clinic_time::today();
    let mut due = 0;

    for reminder in 1..=2 {
        let last_day = deadlines
            .after_working_days(from, days * i32::from(reminder), SetBy::Clinic)
            .await?;
        if today > last_day {
            due = reminder;
        }
    }

    Ok(due)
}
