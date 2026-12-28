use laravel::console::{Console, command};

use crate::models::{GuidelineRevision, RevisionStatus};
use crate::services::guideline_publishing;

/// Embed published guidelines again after `EMBEDDINGS_MODEL` has changed.
#[command("guidelines:embed")]
pub async fn embed_guidelines(console: &mut Console) -> laravel::Result<()> {
    let published = GuidelineRevision::query()
        .filter(GuidelineRevision::status.eq(RevisionStatus::Published))
        .get()
        .await?;
    let mut embedded = 0;
    for revision in published {
        loop {
            match guideline_publishing::embed_some(revision.id).await? {
                0 => break,
                chunks => embedded += chunks,
            }
        }
    }
    console.success(format!("{embedded} chunks embedded."));

    Ok(())
}
