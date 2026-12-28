use laravel::schedule::{self, Schedule};

use crate::services::{audit, avatars, heads};

#[schedule::tasks]
fn schedule(schedule: &mut Schedule) {
    // Each `schedule:run` (Dokploy's cron, every minute) is its own process, so overlap and
    // one-runner locks need a shared store; CACHE_STORE may be `memory`...
    schedule.use_cache("database");

    schedule
        .call(avatars::prune_stale_uploads)
        .name("avatars:prune-stale-uploads")
        .every_fifteen_minutes()
        .on_one_runner()
        .without_overlapping();

    schedule
        .call(audit::write_queued)
        .name("audit:write-queued")
        .every_minute()
        .on_one_runner()
        .without_overlapping();

    // Just after midnight in Vietnam...
    schedule
        .call(heads::log_expired)
        .name("heads:log-expired")
        .daily_at("17:05")
        .on_one_runner()
        .without_overlapping();

    // 08:00 in Vietnam...
    schedule
        .call(heads::remind_about_absence)
        .name("heads:remind-about-absence")
        .daily_at("01:00")
        .on_one_runner()
        .without_overlapping();
}
