use laravel::Application;
use laravel::foundation::ApplicationBuilder;

/// Create a fresh application for tests, reading `.env.testing` or `.env` with the overrides below.
pub fn create() -> Application {
    configure().create()
}

pub fn configure() -> ApplicationBuilder {
    crate::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            ("APP_ENV", "testing"),
            ("APP_DEBUG", "true"),
            ("BCRYPT_ROUNDS", "4"),
            ("JWT_SECRET", "test-jwt-secret-key-for-prelude-health-tests"),
            ("GOOGLE_CLIENT_ID", "test-google-client-id"),
            ("GOOGLE_CLIENT_SECRET", "test-google-client-secret"),
            ("BROADCAST_CONNECTION", "discard"),
            ("CACHE_STORE", "memory"),
            ("CHAT_MODEL", "test-chat"),
            ("EMBEDDINGS_MODEL", "test-embeddings"),
            ("FEATURE_STORE", "memory"),
            ("MAIL_MAILER", "log"),
            ("OTEL_SDK_DISABLED", "true"),
            ("QUEUE_CONNECTION", "sync"),
            ("SEARCH_ENGINE", "database"),
            ("SESSION_DRIVER", "memory"),
            ("SMS_SENDER", "log"),
            ("SUPER_ADMINS", ""),
            ("WORKFLOW_STORE", "memory"),
        ])
        .refresh_database()
}
