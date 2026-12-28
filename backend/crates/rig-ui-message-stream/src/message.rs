use rig_core::completion::Message;
use serde::{Deserialize, Serialize};

/// A message as `useChat` sends it. Mirrors `UIMessage` in the AI SDK, as far as its text goes.
#[derive(Clone, Debug, Deserialize)]
#[cfg_attr(feature = "laravel", derive(laravel::validation::Validate))]
pub struct UiMessage {
    pub role: Role,
    pub parts: Vec<UiPart>,
}

/// System messages are refused: they would let the page give the agent instructions.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[cfg_attr(feature = "laravel", derive(laravel::prelude::Enum))]
#[serde(rename_all = "lowercase")]
pub enum Role {
    User,
    Assistant,
}

/// Any part of a message: text, reasoning, a tool call, a file, …
#[derive(Clone, Debug, Deserialize)]
#[cfg_attr(feature = "laravel", derive(laravel::validation::Validate))]
pub struct UiPart {
    #[serde(rename = "type")]
    pub kind: String,
    /// Reasoning has some too.
    pub text: Option<String>,
}

/// What one side said, as plain text.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct Turn {
    pub role: Role,
    pub text: String,
}

/// A question, and what was said before it.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Conversation {
    pub question: String,
    pub history: Vec<Turn>,
}

impl Conversation {
    /// Reads the text of `messages`. `None` unless the last one is a question.
    pub fn from_messages(messages: Vec<UiMessage>) -> Option<Self> {
        let mut history: Vec<Turn> = messages
            .into_iter()
            .map(Turn::from)
            // A reply that was stopped before its first word.
            .filter(|turn| !turn.text.is_empty())
            // Models want a question first, which a page that drops old messages may not send.
            .skip_while(|turn| turn.role == Role::Assistant)
            .collect();
        let question = history.pop_if(|turn| turn.role == Role::User)?.text;
        Some(Self { question, history })
    }
}

impl From<UiMessage> for Turn {
    fn from(message: UiMessage) -> Self {
        let text: String = message
            .parts
            .into_iter()
            .filter(|part| part.kind == "text")
            .filter_map(|part| part.text)
            .collect();
        Self {
            role: message.role,
            text: text.trim().to_owned(),
        }
    }
}

impl From<Turn> for Message {
    fn from(turn: Turn) -> Self {
        match turn.role {
            Role::User => Self::user(turn.text),
            Role::Assistant => Self::assistant(turn.text),
        }
    }
}
