use laravel::config::Section;
use laravel::prelude::*;
use rig_ui_message_stream::{Conversation, UiMessage, UiMessageStream};

use crate::config::ai::Ai;
use crate::models::{Account, GuidelinePolicy};
use crate::services::{chat_screening, guideline_chat};

/// The conversation as the AI SDK holds it. The server keeps none of it.
#[laravel::input]
#[validate(authorize(GuidelinePolicy::ask))]
pub struct StoreChatMessage {
    /// Only their text is read: what tools found is searched again rather than taken from the browser.
    #[validate(required, max_items(50))]
    pub messages: Vec<UiMessage>,
}

pub async fn store(
    Authenticated(_): Authenticated<Account>,
    config: Section<Ai>,
    Valid(input): Valid<StoreChatMessage>,
) -> laravel::Result<UiMessageStream> {
    if config.key.is_empty() {
        laravel::abort!(503, "The assistant isn't set up yet.");
    }
    let Some(conversation) = Conversation::from_messages(input.messages) else {
        laravel::abort!(422, "The last message must be a question.");
    };

    chat_screening::check(&config, &conversation).await?;
    Ok(guideline_chat::answer(&config, conversation))
}
