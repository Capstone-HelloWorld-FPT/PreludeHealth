use laravel::schedule::{self, Schedule};

use crate::services::avatars;

#[schedule::tasks]
fn schedule(schedule: &mut Schedule) {
    schedule
        .call(avatars::prune_stale_uploads)
        .name("avatars:prune-stale-uploads")
        .every_fifteen_minutes()
        .on_one_runner()
        .without_overlapping();
}
