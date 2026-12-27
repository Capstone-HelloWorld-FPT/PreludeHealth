//! BE-05: files people attach, such as a signed paper or a photo of a document.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[async_trait]
pub trait Files: Send + Sync {
    /// Whether `account_id` uploaded this file as `kind` and it passed the checks, so a record may refer to it.
    async fn is_usable(&self, file_id: Uuid, kind: &str, account_id: i64) -> laravel::Result<bool>;
}

/// Knows no files until a test adds their ids.
#[derive(Default)]
pub struct FakeFiles {
    pub usable: Canned<Vec<Uuid>>,
}

#[async_trait]
impl Files for FakeFiles {
    async fn is_usable(&self, file_id: Uuid, _kind: &str, _account_id: i64) -> laravel::Result<bool> {
        Ok(self.usable.get().contains(&file_id))
    }
}

#[singleton(as = dyn Files)]
async fn files() -> laravel::Result<FakeFiles> {
    super::fake("files")
}
