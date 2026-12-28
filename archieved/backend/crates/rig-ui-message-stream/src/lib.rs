//! Streams a [Rig](https://docs.rs/rig-agent) agent's run to a page that uses the AI SDK, by speaking
//! its [UI message stream protocol](https://ai-sdk.dev/docs/ai-sdk-ui/stream-protocol), version 1.
//!
//! [`Conversation`] reads the messages `useChat` sends, and [`UiMessageStream`] turns a run into the
//! reply:
//!
//! ```no_run
//! # use rig_agent::agent::Agent;
//! use rig_ui_message_stream::{Conversation, UiMessage, UiMessageStream};
//!
//! fn reply(agent: &Agent, messages: Vec<UiMessage>) -> Option<UiMessageStream> {
//!     let Conversation { question, history } = Conversation::from_messages(messages)?;
//!     let run = agent.prompt(question).history(history).stream();
//!     Some(
//!         UiMessageStream::new(run)
//!             .on_error(|_| "Something went wrong.".to_owned())
//!             .finish_metadata(|text| serde_json::json!({ "characters": text.chars().count() })),
//!     )
//! }
//! ```
//!
//! With the `laravel` feature, a handler can return the [`UiMessageStream`] itself. Elsewhere, send each
//! [`Chunk`] as JSON in an unnamed server-sent event, then [`DONE`], with the [`VERSION_HEADER`].

mod chunk;
mod message;
#[cfg(feature = "laravel")]
mod response;
mod stream;

pub use chunk::{Chunk, FinishReason};
pub use message::{Conversation, Role, Turn, UiMessage, UiPart};
pub use stream::UiMessageStream;

/// The response header that names the protocol and its version.
pub const VERSION_HEADER: (&str, &str) = ("x-vercel-ai-ui-message-stream", "v1");

/// The data of the event that ends the response.
pub const DONE: &str = "[DONE]";
