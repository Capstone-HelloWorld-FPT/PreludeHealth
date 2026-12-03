use laravel::config::Section;

#[derive(Clone, Section)]
pub struct AuthConfig {
    #[env("JWT_SECRET", default = "")]
    pub jwt_secret: String,
    #[env("JWT_ACCESS_TTL_MINUTES", default = 15)]
    pub access_ttl_minutes: i64,
    #[env("JWT_REFRESH_TTL_DAYS", default = 30)]
    pub refresh_ttl_days: i64,
    #[env("EMAIL_OTP_TTL_MINUTES", default = 10)]
    pub otp_ttl_minutes: i64,
}

#[derive(Clone, Section)]
pub struct GoogleOAuthConfig {
    #[env("GOOGLE_CLIENT_ID", default = "")]
    pub client_id: String,
    #[env("GOOGLE_CLIENT_SECRET", default = "")]
    pub client_secret: String,
    #[env("GOOGLE_REDIRECT_URI", default = "/api/auth/google/callback")]
    pub redirect_uri: String,
}

impl GoogleOAuthConfig {
    pub fn is_configured(&self) -> bool {
        !self.client_id.is_empty() && !self.client_secret.is_empty()
    }

    pub fn resolved_redirect_uri(&self, app_url: &str) -> String {
        if self.redirect_uri.starts_with("http://") || self.redirect_uri.starts_with("https://") {
            return self.redirect_uri.clone();
        }

        let base = app_url.trim_end_matches('/');
        let path = if self.redirect_uri.starts_with('/') {
            self.redirect_uri.as_str()
        } else {
            return format!("{base}/{}", self.redirect_uri);
        };

        format!("{base}{path}")
    }
}
