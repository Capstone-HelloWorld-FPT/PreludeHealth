use laravel::config::Section;

/// Prelude's private imgproxy. Only the backend calls it, after checking access; its URLs never
/// reach a browser.
#[derive(Clone, Section)]
pub struct Imgproxy {
    /// Base URL, e.g. `http://prelude-imgproxy-private:8080` on dokploy-network.
    #[env("IMGPROXY_URL", default = "http://127.0.0.1:8080")]
    pub url: String,
    /// Hex-encoded signing key and salt, the same pair as on the imgproxy service.
    #[env("IMGPROXY_KEY", default = "")]
    pub key: String,
    #[env("IMGPROXY_SALT", default = "")]
    pub salt: String,
    /// The bucket imgproxy reads, which is the `private` disk's bucket.
    #[env("S3_PRIVATE_BUCKET", default = "prelude-private")]
    pub bucket: String,
}
