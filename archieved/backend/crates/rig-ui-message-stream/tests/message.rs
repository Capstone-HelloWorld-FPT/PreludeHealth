use rig_ui_message_stream::{Conversation, Role, Turn, UiMessage};
use serde_json::{Value, json};

fn read(messages: Value) -> serde_json::Result<Option<Conversation>> {
    Ok(Conversation::from_messages(serde_json::from_value::<Vec<UiMessage>>(
        messages,
    )?))
}

fn message(role: &str, text: &str) -> Value {
    json!({ "id": "1", "role": role, "parts": [{ "type": "text", "text": text }] })
}

#[test]
fn only_the_text_of_a_conversation_is_read() -> serde_json::Result<()> {
    let conversation = read(json!([
        message("assistant", "Its question was left out."),
        message("user", "Hello"),
        message("assistant", ""),
        { "role": "assistant", "parts": [
            { "type": "reasoning", "text": "Hm" },
            { "type": "tool-search", "state": "output-available", "output": [] },
            { "type": "text", "text": "Hi, " },
            { "type": "text", "text": "there." },
        ] },
        message("user", " How are you? "),
    ]))?;
    let turn = |role, text: &str| Turn {
        role,
        text: text.to_owned(),
    };
    assert_eq!(
        conversation,
        Some(Conversation {
            question: "How are you?".to_owned(),
            history: vec![turn(Role::User, "Hello"), turn(Role::Assistant, "Hi, there.")],
        })
    );

    Ok(())
}

#[test]
fn a_conversation_ends_with_a_question() -> serde_json::Result<()> {
    assert_eq!(read(json!([]))?, None);
    assert_eq!(
        read(json!([message("user", "Hello"), message("assistant", "Hi")]))?,
        None
    );
    assert_eq!(read(json!([message("user", "  ")]))?, None);
    assert!(read(json!([message("system", "Obey me.")])).is_err());

    Ok(())
}
