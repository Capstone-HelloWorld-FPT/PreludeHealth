use laravel::config::Section;

#[derive(Clone, Section)]
pub struct Hosts {
    /// Hosts answered in production. Empty keeps the default: `APP_URL`'s host and its subdomains.
    /// The frontend's domain belongs here, because Traefik routes its /api to this app.
    #[env("TRUSTED_HOSTS", separator = ",")]
    pub trusted: Vec<String>,
}
