//! Streams a [Rig](https://docs.rs/rig-agent) agent's run to a page that uses the AI SDK, by speaking
//! its [UI message stream protocol](https://ai-sdk.dev/docs/ai-sdk-ui/stream-protocol), version 1.
//!
//! [`UiMessageStream`] turns the items of a run into [`Chunk`]s. It knows nothing about HTTP: send each
//! chunk as JSON in an unnamed server-sent event, then [`DONE`], with the [`VERSION_HEADER`].
//!
//! ```no_run
//! # fn reply(agent: rig_agent::agent::Agent) {
//! use rig_ui_message_stream::UiMessageStream;
//!
//! let chunks = UiMessageStream::new("msg_1", agent.prompt("Hello").stream())
//!     .on_error(|error| {
//!         eprintln!("{error}");
//!         "Something went wrong.".to_owned()
//!     })
//!     .finish_metadata(|text| serde_json::json!({ "characters": text.chars().count() }));
//! # }
//! ```

mod chunk;
mod stream;

pub use chunk::{Chunk, FinishReason};
pub use stream::UiMessageStream;

/// The response header that names the protocol and its version.
pub const VERSION_HEADER: (&str, &str) = ("x-vercel-ai-ui-message-stream", "v1");

/// The data of the event that ends the response.
pub const DONE: &str = "[DONE]";
