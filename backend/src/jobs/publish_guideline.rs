use laravel::queue::{Queueable, job};

use crate::services::guideline_publishing;

/// Embeds one batch of a revision's chunks and queues itself again until the revision is published,
/// so that a long guideline neither times out nor starts over when a worker restarts.
#[derive(Queueable)]
pub struct PublishGuideline {
    pub revision_id: i64,
}

#[job(name = "guidelines.publish", tries = 3, backoff = [10.seconds(), 1.minutes()], timeout = 3.minutes())]
impl PublishGuideline {
    async fn handle(self) -> laravel::Result<()> {
        if !guideline_publishing::advance(self.revision_id).await? {
            self.dispatch().await?;
        }
        Ok(())
    }

    async fn failed(self, _error: &laravel::Error) -> laravel::Result<()> {
        guideline_publishing::give_up(self.revision_id).await
    }
}
