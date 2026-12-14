//! Runs are written as Rig serializes them, and replies as the AI SDK reads them.

use futures_executor::block_on;
use futures_util::{StreamExt, stream};
use rig_agent::agent::MultiTurnStreamItem;
use rig_agent::completion::PromptError;
use rig_ui_message_stream::UiMessageStream;
use serde_json::{Value, json};

type Run = Vec<Result<MultiTurnStreamItem, PromptError>>;

fn reply(items: Vec<Value>, error: Option<PromptError>) -> serde_json::Result<UiMessageStream> {
    let mut run: Run = Vec::new();
    for item in items {
        run.push(Ok(serde_json::from_value(item)?));
    }
    run.extend(error.map(Err));
    Ok(UiMessageStream::new("msg_1", Box::pin(stream::iter(run))))
}

fn chunks(reply: UiMessageStream) -> serde_json::Result<Value> {
    serde_json::to_value(block_on(reply.collect::<Vec<_>>()))
}

fn event(event: Value) -> Value {
    json!({ "type": "streamAssistantItem", "item": "event", "value": event })
}

fn text(part: u32, words: &str) -> [Value; 3] {
    [
        event(json!({ "event": "start", "part": part, "kind": "text" })),
        event(json!({ "event": "text", "part": part, "text": words })),
        event(json!({ "event": "end", "part": part, "content": { "type": "text", "text": words } })),
    ]
}

fn answered(reason: &str) -> Value {
    json!({ "type": "completionCall", "call_index": 0, "usage": {}, "raw": null, "finish_reason": reason })
}

#[test]
fn a_failed_run_ends_with_an_error_that_hides_its_cause() -> serde_json::Result<()> {
    let error = || {
        Some(PromptError::Cancelled {
            chat_history: Vec::new(),
            reason: "secret".to_owned(),
        })
    };
    assert_eq!(
        chunks(reply(Vec::new(), error())?)?,
        json!([
            { "type": "start", "messageId": "msg_1" },
            { "type": "error", "errorText": "An error occurred." },
        ])
    );
    let told = reply(Vec::new(), error())?.on_error(ToString::to_string);
    assert_eq!(chunks(told)?[1]["errorText"], "the run was cancelled: secret");

    Ok(())
}

#[test]
fn a_retried_step_takes_back_its_text() -> serde_json::Result<()> {
    let mut run = text(0, "Wrong").to_vec();
    run.push(answered("stop"));
    run.push(json!({ "type": "modelTurnRetried", "turn": 1 }));
    run.extend(text(0, "Right"));
    run.push(answered("length"));

    let reply = reply(run, None)?.finish_metadata(|text| json!({ "text": text }));
    assert_eq!(
        chunks(reply)?,
        json!([
            { "type": "start", "messageId": "msg_1" },
            { "type": "start-step" },
            { "type": "text-start", "id": "1-0" },
            { "type": "text-delta", "id": "1-0", "delta": "Wrong" },
            { "type": "text-end", "id": "1-0" },
            { "type": "reset-step" },
            { "type": "finish-step" },
            { "type": "start-step" },
            { "type": "text-start", "id": "2-0" },
            { "type": "text-delta", "id": "2-0", "delta": "Right" },
            { "type": "text-end", "id": "2-0" },
            { "type": "finish-step" },
            { "type": "finish", "finishReason": "length", "messageMetadata": { "text": "Right" } },
        ])
    );

    Ok(())
}

#[test]
fn tools_answer_inside_the_step_that_called_them() -> serde_json::Result<()> {
    let call =
        |id: &str| json!({ "id": { "provider": id }, "function": { "name": "search", "arguments": { "q": id } } });
    let result = |id: &str, content: Value, is_error: bool| {
        json!({ "type": "toolResult", "tool_result": {
            "call": { "provider": id }, "name": "search", "content": [content], "is_error": is_error,
        } })
    };
    let mut run = text(0, "Searching.").to_vec();
    run.extend([
        answered("tool_calls"),
        json!({ "type": "toolCall", "tool_call": call("a") }),
        json!({ "type": "toolCall", "tool_call": call("b") }),
        result("a", json!({ "type": "json", "value": [1, 2] }), false),
        result("b", json!({ "type": "text", "text": "No more searches." }), true),
    ]);
    run.extend(text(0, "Done."));
    run.push(answered("stop"));

    let chunks = chunks(reply(run, None)?)?;
    let chunks = chunks.as_array().cloned().unwrap_or_default();
    assert_eq!(
        chunks[5..11],
        [
            json!({ "type": "tool-input-available", "toolCallId": "a", "toolName": "search", "input": { "q": "a" } }),
            json!({ "type": "tool-input-available", "toolCallId": "b", "toolName": "search", "input": { "q": "b" } }),
            json!({ "type": "tool-output-available", "toolCallId": "a", "output": [1, 2] }),
            json!({ "type": "tool-output-error", "toolCallId": "b", "errorText": "No more searches." }),
            json!({ "type": "finish-step" }),
            json!({ "type": "start-step" }),
        ]
    );
    assert_eq!(
        chunks.last(),
        Some(&json!({ "type": "finish", "finishReason": "stop" }))
    );

    Ok(())
}
