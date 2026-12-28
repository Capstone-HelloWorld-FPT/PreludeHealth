//! Days as the clinic counts them: the database and the clock are in UTC, the clinic is in Vietnam.

use laravel::time::civil::{Date, Time};
use laravel::time::tz::{self, TimeZone};
use laravel::time::{Timestamp, ZonedDateTime};

fn zone() -> TimeZone {
    // Vietnam has had no daylight saving since 1975, so a fixed offset is exact...
    TimeZone::fixed(tz::offset(7))
}

pub fn date_of(at: Timestamp) -> Date {
    ZonedDateTime::new(at, zone()).date()
}

pub fn today() -> Date {
    date_of(laravel::now().into())
}

pub fn at(date: Date, time: Time) -> laravel::Result<Timestamp> {
    Ok(zone().to_timestamp(date.to_datetime(time))?)
}

/// The first moment of the day.
pub fn start_of(date: Date) -> laravel::Result<Timestamp> {
    at(date, Time::midnight())
}
