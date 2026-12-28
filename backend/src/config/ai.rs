use laravel::config::Section;

/// The models behind guideline search and the chat, reached through one OpenAI-compatible API.
#[derive(Clone, Section)]
pub struct Ai {
    /// Base URL, ending in `/v1`.
    #[env("AI_GATEWAY_URL", default = "https://ai-gateway.vercel.sh/v1")]
    pub url: String,
    /// Empty: guidelines can't be published and the chat is off.
    #[env("AI_GATEWAY_API_KEY", default = "")]
    pub key: String,
    /// Must be able to call tools.
    #[env("CHAT_MODEL", default = "anthropic/claude-haiku-5.5")]
    pub chat_model: String,
    /// Reads every conversation before the chat model does, so it should be small and quick. Must
    /// support structured outputs.
    #[env("SCREENING_MODEL", default = "anthropic/claude-haiku-5.5")]
    pub screening_model: String,
    /// Texts are laid out the way Gemini Embedding 2 asks for. After changing the model, run
    /// `guidelines:embed`.
    #[env("EMBEDDINGS_MODEL", default = "google/gemini-embedding-2")]
    pub embeddings_model: String,
}
