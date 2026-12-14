use std::collections::VecDeque;
use std::mem;
use std::pin::Pin;
use std::task::{Context, Poll};

use futures_core::Stream;
use rig_agent::agent::{MultiTurnStreamItem, StreamingResult};
use rig_agent::completion::PromptError;
use rig_core::message::{AssistantContent, ToolResult};
use rig_core::streaming::{Item, PartKind, StreamEvent};
use serde_json::Value;

use crate::{Chunk, FinishReason};

type OnError = Box<dyn FnMut(&PromptError) -> String + Send>;
type FinishMetadata = Box<dyn FnOnce(&str) -> Value + Send>;

/// The [`Chunk`]s of one reply. Dropping it drops the run, with the model call it is waiting for.
pub struct UiMessageStream {
    /// `None` once the run is over.
    run: Option<StreamingResult>,
    pending: VecDeque<Chunk>,
    reply: Reply,
    on_error: OnError,
    finish_metadata: Option<FinishMetadata>,
}

impl UiMessageStream {
    /// `message_id` is what the page will know the reply by.
    pub fn new(message_id: impl Into<String>, run: StreamingResult) -> Self {
        let message_id = message_id.into();
        Self {
            run: Some(run),
            pending: VecDeque::from([Chunk::Start { message_id }]),
            reply: Reply::default(),
            on_error: Box::new(|_| "An error occurred.".to_owned()),
            finish_metadata: None,
        }
    }

    /// What the page shows when the run fails. Says nothing about the error by default.
    #[must_use]
    pub fn on_error(mut self, text: impl FnMut(&PromptError) -> String + Send + 'static) -> Self {
        self.on_error = Box::new(text);
        self
    }

    /// Attaches metadata to the finished message, made from its whole text.
    #[must_use]
    pub fn finish_metadata(mut self, metadata: impl FnOnce(&str) -> Value + Send + 'static) -> Self {
        self.finish_metadata = Some(Box::new(metadata));
        self
    }

    fn finish(&mut self) {
        if self.reply.state != StepState::Closed {
            self.pending.push_back(Chunk::FinishStep);
        }
        self.pending.push_back(Chunk::Finish {
            finish_reason: self.reply.finish_reason,
            message_metadata: self.finish_metadata.take().map(|metadata| metadata(&self.reply.text)),
        });
    }
}

impl Stream for UiMessageStream {
    type Item = Chunk;

    fn poll_next(mut self: Pin<&mut Self>, context: &mut Context<'_>) -> Poll<Option<Chunk>> {
        let this = &mut *self;
        loop {
            if let Some(chunk) = this.pending.pop_front() {
                return Poll::Ready(Some(chunk));
            }
            let Some(run) = &mut this.run else {
                return Poll::Ready(None);
            };
            match std::task::ready!(run.as_mut().poll_next(context)) {
                Some(Ok(item)) => this.reply.read(item, &mut this.pending),
                Some(Err(error)) => {
                    this.run = None;
                    let error_text = (this.on_error)(&error);
                    this.pending.push_back(Chunk::Error { error_text });
                }
                None => {
                    this.run = None;
                    this.finish();
                }
            }
        }
    }
}

struct Reply {
    /// Rig numbers the parts of each step from zero; the AI SDK wants ids unique in the message.
    step: usize,
    state: StepState,
    text: String,
    /// Where the text of the current step starts.
    step_text: usize,
    finish_reason: FinishReason,
}

#[derive(Clone, Copy, PartialEq)]
enum StepState {
    Closed,
    Open,
    /// The model is done; its tools may still be running.
    Answered,
}

impl Default for Reply {
    fn default() -> Self {
        Self {
            step: 0,
            state: StepState::Closed,
            text: String::new(),
            step_text: 0,
            finish_reason: FinishReason::Other,
        }
    }
}

impl Reply {
    fn read(&mut self, item: MultiTurnStreamItem, chunks: &mut VecDeque<Chunk>) {
        match item {
            MultiTurnStreamItem::StreamAssistantItem(Item::Event(event)) => {
                self.open_step(chunks);
                chunks.extend(self.part(event));
            }
            MultiTurnStreamItem::CompletionCall(call) => {
                self.state = StepState::Answered;
                self.finish_reason = call.finish_reason.into();
            }
            MultiTurnStreamItem::ModelTurnRetried { .. } => {
                self.text.truncate(self.step_text);
                chunks.push_back(Chunk::ResetStep);
            }
            MultiTurnStreamItem::ToolCall { tool_call } => chunks.push_back(Chunk::ToolInputAvailable {
                tool_call_id: tool_call.id.to_string(),
                tool_name: tool_call.function.name.to_string(),
                input: tool_call.function.arguments_value(),
            }),
            MultiTurnStreamItem::ToolResult { tool_result } => chunks.push_back(tool_output(&tool_result)),
            _ => {}
        }
    }

    /// The next step starts with the model's next words, once the tools of the last one are done.
    fn open_step(&mut self, chunks: &mut VecDeque<Chunk>) {
        match mem::replace(&mut self.state, StepState::Open) {
            StepState::Open => return,
            StepState::Closed => {}
            StepState::Answered => chunks.push_back(Chunk::FinishStep),
        }
        chunks.push_back(Chunk::StartStep);
        self.step += 1;
        self.step_text = self.text.len();
    }

    /// Tool calls are left out: their id is only known at their end, and Rig reports them again once
    /// it has accepted them.
    fn part(&mut self, event: StreamEvent) -> Option<Chunk> {
        let id = format!("{}-{}", self.step, event.part().index());
        match event {
            StreamEvent::Start {
                kind: PartKind::Text, ..
            } => Some(Chunk::TextStart { id }),
            StreamEvent::Text { text, .. } => {
                self.text.push_str(&text);
                Some(Chunk::TextDelta { id, delta: text })
            }
            StreamEvent::End {
                content: AssistantContent::Text(_),
                ..
            } => Some(Chunk::TextEnd { id }),
            StreamEvent::Start {
                kind: PartKind::Reasoning,
                ..
            } => Some(Chunk::ReasoningStart { id }),
            StreamEvent::Reasoning { text, .. } => Some(Chunk::ReasoningDelta { id, delta: text }),
            StreamEvent::End {
                content: AssistantContent::Reasoning(_),
                ..
            } => Some(Chunk::ReasoningEnd { id }),
            _ => None,
        }
    }
}

fn tool_output(result: &ToolResult) -> Chunk {
    let tool_call_id = result.call.to_string();
    let text = || {
        result
            .content
            .iter()
            .filter_map(|content| content.as_text())
            .collect::<String>()
    };
    if result.is_error {
        // The model read this text too, and may repeat it.
        return Chunk::ToolOutputError {
            tool_call_id,
            error_text: text(),
        };
    }
    let json = result.content.first().and_then(|content| content.as_json());
    Chunk::ToolOutputAvailable {
        tool_call_id,
        output: json.cloned().unwrap_or_else(|| Value::String(text())),
    }
}
