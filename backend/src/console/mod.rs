use laravel::schedule::{self, Schedule};

use crate::services::{audit, avatars};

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
}
