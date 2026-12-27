//! A `409` answer whose `code` tells the client why, as `port/contract/shared.json` describes.

use laravel::errors::{Errors, Status};
use laravel::prelude::*;
use serde_json::json;

#[derive(Debug, thiserror::Error, Status)]
#[error("{message}")]
#[status(409)]
pub struct Refusal {
    /// One of the codes the contract lists for the operation.
    pub code: &'static str,
    pub message: String,
    /// The missing number, for `setting_missing`.
    pub setting: Option<String>,
}

impl Refusal {
    pub fn new(code: &'static str, message: impl Into<String>) -> Self {
        Self {
            code,
            message: message.into(),
            setting: None,
        }
    }

    pub fn setting_missing(key: &str) -> Self {
        Self {
            setting: Some(key.to_owned()),
            ..Self::new("setting_missing", "The clinic hasn't set a number this needs.")
        }
    }
}

pub fn render(errors: &mut Errors) {
    errors.render(|refusal: &Refusal, _, status| {
        let mut body = json!({ "message": refusal.message, "code": refusal.code });
        if let Some(setting) = &refusal.setting {
            body["setting"] = json!(setting);
        }

        Some((status, Json(body)).into_response())
    });
}
