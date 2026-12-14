//! Calls to the models behind the AI Gateway. Questions may describe a patient, so nothing sent or
//! received here is ever logged.

use laravel::http::client;
use laravel::prelude::*;
use rig_agent::AgentBuilder;
use rig_core::providers::openai::OpenAIConfig;
use rig_core::providers::openai::wire::Dialect;
use serde::Deserialize;
use serde_json::json;

use crate::config::ai::Ai;
use crate::models::{Guideline, GuidelineChunk};

/// What `guideline_chunks.embedding` holds.
const DIMENSIONS: usize = 1024;

/// Its Chat Completions API. The URL comes from the configuration.
const AI_GATEWAY: Dialect = Dialect::gateway("ai-gateway", "", "AI_GATEWAY_API_KEY");

pub fn agent(config: &Ai, model: &str) -> AgentBuilder {
    let mut provider = OpenAIConfig::with_key(&AI_GATEWAY, config.key.clone());
    provider.base_url.clone_from(&config.url);
    AgentBuilder::new(provider.client().chat(model))
}

#[derive(Deserialize)]
struct Embeddings {
    data: Vec<Embedding>,
}

#[derive(Deserialize)]
struct Embedding {
    index: usize,
    embedding: Vec<f32>,
}

/// What passages are compared with, written as pgvector reads it: `[0.1,0.2]`.
pub async fn embed_question(question: &str) -> laravel::Result<String> {
    let mut embeddings = embed(vec![format!("task: question answering | query: {question}")]).await?;
    embeddings
        .pop()
        .ok_or_else(|| laravel::Error::msg("the question has no embedding"))
}

/// One vector per chunk, in order, with the decree's title and number prepended for retrieval context.
pub async fn embed_chunks(guideline: &Guideline, chunks: &[GuidelineChunk]) -> laravel::Result<Vec<String>> {
    let texts = chunks.iter().map(|chunk| {
        format!(
            "title: {} ({}) > {} | text: {}",
            guideline.title, guideline.document_number, chunk.heading, chunk.content
        )
    });
    embed(texts.collect()).await
}

async fn embed(texts: Vec<String>) -> laravel::Result<Vec<String>> {
    let config = laravel::config().section::<Ai>().clone();
    let mut embeddings = client::base_url(&config.url)
        .ensure_successful()
        .token(&config.key)
        .post("/embeddings")
        .timeout(2.minutes())
        .json(json!({ "model": config.embeddings_model, "input": texts, "dimensions": DIMENSIONS }))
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
