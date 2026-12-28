mod embed_guidelines;

use laravel::schedule::{self, Schedule};
use laravel::time::ToSpan;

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

    // Production has no worker of its own: publishing a guideline can wait a minute. Last, because
    // the tasks of one run wait for each other. `npm run dev` starts a worker instead...
    schedule
        .command("queue:work --stop-when-empty")
        .every_minute()
        .environments(["production"])
        .on_one_runner()
        .without_overlapping_for(30.minutes());
}
