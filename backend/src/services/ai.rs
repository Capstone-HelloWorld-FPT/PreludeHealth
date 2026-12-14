//! Calls to the embedding and chat models. Questions may describe a patient, so nothing sent or
//! received here is ever logged.

use laravel::http::client::{self, PendingRequest};
use laravel::prelude::*;
use serde::Deserialize;
use serde_json::json;

use crate::config::ai::Ai;

/// What `guideline_chunks.embedding` holds.
const DIMENSIONS: usize = 1024;

#[derive(Deserialize)]
struct Embeddings {
    data: Vec<Embedding>,
}

#[derive(Deserialize)]
struct Embedding {
    index: usize,
    embedding: Vec<f32>,
}

#[derive(Deserialize)]
struct Completion {
    choices: Vec<Choice>,
}

#[derive(Deserialize)]
struct Choice {
    message: Message,
}

#[derive(Deserialize)]
struct Message {
    content: Option<String>,
}

/// One vector per text, in order, written as pgvector reads them: `[0.1,0.2]`.
pub async fn embed(texts: &[String]) -> laravel::Result<Vec<String>> {
    let config = laravel::config().section::<Ai>().clone();
    let mut embeddings = api(&config.embeddings_url, &config.embeddings_key)
        .post("/embeddings")
        .timeout(2.minutes())
        .json(json!({ "model": config.embeddings_model, "input": texts }))
        .await?
        .json::<Embeddings>()?
        .data;
    embeddings.sort_by_key(|embedding| embedding.index);

    if embeddings.len() != texts.len() || embeddings.iter().any(|item| item.embedding.len() != DIMENSIONS) {
        return Err(laravel::Error::msg(format!(
            "{} must return {DIMENSIONS} numbers for each text",
            config.embeddings_model
        )));
    }
    embeddings
        .iter()
        .map(|item| Ok(serde_json::to_string(&item.embedding)?))
        .collect()
}

pub async fn chat(system: &str, user: &str) -> laravel::Result<String> {
    let config = laravel::config().section::<Ai>().clone();
    let completion: Completion = api(&config.chat_url, &config.chat_key)
        .post("/chat/completions")
        .timeout(90.seconds())
        .json(json!({
            "model": config.chat_model,
            "temperature": 0,
            "messages": [
                { "role": "system", "content": system },
                { "role": "user", "content": user },
            ],
        }))
        .await?
        .json()?;

    Ok(completion
        .choices
        .into_iter()
        .next()
        .and_then(|choice| choice.message.content)
        .unwrap_or_default())
}

fn api(url: &str, key: &str) -> PendingRequest {
    let api = client::base_url(url).ensure_successful();
    if key.is_empty() { api } else { api.token(key) }
}
