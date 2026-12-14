use laravel::config::Section;

/// The models behind guideline search, reached through the OpenAI-compatible API that Ollama, vLLM
/// and most hosted providers speak.
#[derive(Clone, Section)]
pub struct Ai {
    /// Base URL, ending in `/v1`.
    #[env("EMBEDDINGS_URL", default = "http://127.0.0.1:11434/v1")]
    pub embeddings_url: String,
    /// Must give 1,024 numbers. After changing it, run `guidelines:embed`.
    #[env("EMBEDDINGS_MODEL", default = "bge-m3")]
    pub embeddings_model: String,
    #[env("EMBEDDINGS_API_KEY", default = "")]
    pub embeddings_key: String,
    #[env("CHAT_URL", default = "http://127.0.0.1:11434/v1")]
    pub chat_url: String,
    /// Empty: questions find passages but get no written answer.
    #[env("CHAT_MODEL", default = "")]
    pub chat_model: String,
    #[env("CHAT_API_KEY", default = "")]
    pub chat_key: String,
}
