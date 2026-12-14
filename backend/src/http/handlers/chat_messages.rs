use laravel::config::Section;
use laravel::http::sse::{Event, EventStream};
use laravel::prelude::*;
use laravel::str;
use laravel::stream::StreamExt;
use rig_agent::completion::PromptError;
use rig_ui_message_stream::{UiMessageStream, VERSION_HEADER};
use serde::{Deserialize, Serialize};
use serde_json::json;

use crate::config::ai::Ai;
use crate::models::{GuidelinePolicy, User};
use crate::services::guideline_chat::{self, Turn};

/// The conversation as the AI SDK holds it. The server keeps none of it.
#[laravel::input]
#[validate(authorize(GuidelinePolicy::ask))]
pub struct StoreChatMessage {
    #[validate(required, max_items(50))]
    pub messages: Vec<ChatMessage>,
}

#[laravel::input]
pub struct ChatMessage {
    pub role: ChatRole,
    pub parts: Vec<ChatPart>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "lowercase")]
pub enum ChatRole {
    User,
    Assistant,
}

/// Only text is read: what tools found is searched again rather than taken from the browser.
#[laravel::input]
pub struct ChatPart {
    /// The page stops questions at 4,000 characters; replies come back longer.
    #[validate(max_length(30_000))]
    pub text: Option<String>,
}

pub async fn store(
    Authenticated(_): Authenticated<User>,
    config: Section<Ai>,
    Valid(input): Valid<StoreChatMessage>,
) -> laravel::Result<impl IntoResponse> {
    if config.key.is_empty() {
        laravel::abort!(503, "The assistant isn't set up yet.");
    }
    let mut turns: Vec<Turn> = input
        .messages
        .into_iter()
        .map(|message| Turn {
            from_user: message.role == ChatRole::User,
            text: message
                .parts
                .into_iter()
                .filter_map(|part| part.text)
                .collect::<String>()
                .trim()
                .to_owned(),
        })
        // A reply that was stopped before its first word.
        .filter(|turn| !turn.text.is_empty())
        // Models want a question first, and the page drops the oldest messages of a long chat.
        .skip_while(|turn| !turn.from_user)
        .collect();
    let Some(question) = turns.pop_if(|turn| turn.from_user) else {
        laravel::abort!(422, "The last message must be a question.");
    };

    let (run, sources) = guideline_chat::answer(&config, question.text, turns);
    // When the reader leaves, the response is dropped, and the model call with it.
    let reply = UiMessageStream::new(str::uuid().to_string(), run)
        .on_error(|error| {
            // Its message may quote the conversation, which is never logged.
            tracing::warn!(kind = kind_of(error), "the chat agent failed");
            "The assistant couldn't finish this reply. Try again.".to_owned()
        })
        .finish_metadata(move |text| json!({ "supported": sources.support(text) }));

    Ok(EventStream::new(reply.map(|chunk| Event::message(Json(chunk))))
        .end_with(Event::message(rig_ui_message_stream::DONE))
        .with_header(VERSION_HEADER.0, VERSION_HEADER.1))
}

fn kind_of(error: &PromptError) -> &'static str {
    match error {
        PromptError::Provider(_) | PromptError::Report(_) => "provider",
        PromptError::MaxTurns { .. } => "max_turns",
        PromptError::Cancelled { .. } => "cancelled",
        _ => "other",
    }
}
