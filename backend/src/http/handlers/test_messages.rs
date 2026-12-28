use laravel::config::Section;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::config::sms::SmsConfig;
use crate::models::TestMessage;

/// Public, because people read their activation link here before they can sign in.
pub async fn index(sms: Section<SmsConfig>) -> laravel::Result<Json<Value>> {
    if !sms.uses_inbox() {
        return Err(laravel::abort(404));
    }
    let messages = TestMessage::query()
        .order_by(TestMessage::sent_at.desc())
        .order_by(TestMessage::id.desc())
        .limit(100)
        .get()
        .await?;

    Ok(Json(json!({ "messages": messages })))
}
