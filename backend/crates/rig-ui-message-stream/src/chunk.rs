use serde::Serialize;
use serde_json::Value;

/// One JSON message of the protocol. Mirrors `UIMessageChunk` in the AI SDK, as far as Rig's runs need.
#[derive(Clone, Debug, PartialEq, Serialize)]
#[serde(tag = "type", rename_all = "kebab-case", rename_all_fields = "camelCase")]
#[non_exhaustive]
pub enum Chunk {
    /// The message the rest belongs to.
    Start {
        message_id: String,
    },
    /// Opens a step: one call of the model, with the tools it asked for.
    StartStep,
    FinishStep,
    /// Takes back every part the current step sent.
    ResetStep,
    TextStart {
        id: String,
    },
    TextDelta {
        id: String,
        delta: String,
    },
    TextEnd {
        id: String,
    },
    ReasoningStart {
        id: String,
    },
    ReasoningDelta {
        id: String,
        delta: String,
    },
    ReasoningEnd {
        id: String,
    },
    /// The model called a tool.
    ToolInputAvailable {
        tool_call_id: String,
        tool_name: String,
        input: Value,
    },
    ToolOutputAvailable {
        tool_call_id: String,
        output: Value,
    },
    ToolOutputError {
        tool_call_id: String,
        error_text: String,
    },
    /// Ends the message early. The page shows `error_text`.
    Error {
        error_text: String,
    },
    Finish {
        finish_reason: FinishReason,
        #[serde(skip_serializing_if = "Option::is_none")]
        message_metadata: Option<Value>,
    },
}

/// Why the model stopped.
#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize)]
#[serde(rename_all = "kebab-case")]
#[non_exhaustive]
pub enum FinishReason {
    Stop,
    Length,
    ContentFilter,
    ToolCalls,
    Other,
}

impl From<Option<rig_core::completion::FinishReason>> for FinishReason {
    fn from(reason: Option<rig_core::completion::FinishReason>) -> Self {
        use rig_core::completion::FinishReason as Rig;

        match reason {
            Some(Rig::Stop) => Self::Stop,
            Some(Rig::Length) => Self::Length,
            Some(Rig::ContentFilter) => Self::ContentFilter,
            Some(Rig::ToolCalls) => Self::ToolCalls,
            _ => Self::Other,
        }
    }
}
