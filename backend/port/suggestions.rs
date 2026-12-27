//! BE-39: exercises the AI service suggests for a draft roadmap.

use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use super::Canned;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Suggestion {
    pub technique_id: Uuid,
    /// The passages of active guidelines behind it. The caller drops a suggestion that has none.
    pub section_ids: Vec<Uuid>,
}

#[async_trait]
pub trait Suggestions: Send + Sync {
    /// Suggestions chosen from `suitable` only. Send no name, phone or id number with the request.
    /// An empty list, a timeout or an error all mean the doctor writes the roadmap by hand.
    async fn for_examination(&self, examination_id: Uuid, suitable: &[Uuid]) -> laravel::Result<Vec<Suggestion>>;
}

/// Suggests nothing until a test says so. It may suggest what isn't suitable, as the AI can.
#[derive(Default)]
pub struct FakeSuggestions {
    pub suggestions: Canned<Vec<Suggestion>>,
}

#[async_trait]
impl Suggestions for FakeSuggestions {
    async fn for_examination(&self, _examination_id: Uuid, _suitable: &[Uuid]) -> laravel::Result<Vec<Suggestion>> {
        Ok(self.suggestions.get())
    }
}

#[singleton(as = dyn Suggestions)]
async fn suggestions() -> laravel::Result<FakeSuggestions> {
    super::fake("suggestions")
}
