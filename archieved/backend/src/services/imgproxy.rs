use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use hmac::{Hmac, KeyInit, Mac};
use laravel::http::client;
use laravel::prelude::*;
use sha2::Sha256;

use crate::config::imgproxy::Imgproxy;

/// What imgproxy may be asked to encode, best first. Every browser takes JPEG...
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Format {
    Avif,
    Webp,
    Jpeg,
}

impl Format {
    /// The best format an `Accept` header allows.
    pub fn negotiate(accept: Option<&str>) -> Self {
        let accept = accept.unwrap_or_default();
        if accept.contains("image/avif") {
            Self::Avif
        } else if accept.contains("image/webp") {
            Self::Webp
        } else {
            Self::Jpeg
        }
    }

    pub fn extension(self) -> &'static str {
        match self {
            Self::Avif => "avif",
            Self::Webp => "webp",
            Self::Jpeg => "jpg",
        }
    }

    pub fn content_type(self) -> &'static str {
        match self {
            Self::Avif => "image/avif",
            Self::Webp => "image/webp",
            Self::Jpeg => "image/jpeg",
        }
    }
}

/// A square crop of a private object, `size` pixels wide, in `format`.
pub async fn square(key: &str, size: u32, format: Format) -> laravel::Result<Vec<u8>> {
    let config = laravel::config().section::<Imgproxy>().clone();
    let path = format!(
        "/rs:fill:{size}:{size}/q:80/plain/s3://{}/{key}@{}",
        config.bucket,
        format.extension()
    );
    let url = format!("{}/{}{path}", config.url.trim_end_matches('/'), sign(&config, &path)?);

    let response = client::get(url).timeout(10_i64.seconds()).ensure_successful().await?;

    Ok(response.bytes().to_vec())
}

/// imgproxy's signature: HMAC-SHA256 over salt + path, keyed with the key, base64url...
fn sign(config: &Imgproxy, path: &str) -> laravel::Result<String> {
    let key = hex::decode(&config.key)?;
    let salt = hex::decode(&config.salt)?;

    let mut mac = Hmac::<Sha256>::new_from_slice(&key)?;
    mac.update(&salt);
    mac.update(path.as_bytes());

    Ok(URL_SAFE_NO_PAD.encode(mac.finalize().into_bytes()))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn signs_like_imgproxy_documents() {
        // The example from imgproxy's signing docs (key "secret", salt "hello")...
        let config = Imgproxy {
            url: String::new(),
            key: hex::encode("secret"),
            salt: hex::encode("hello"),
            bucket: String::new(),
        };
        let path = "/rs:fill:300:400:0/g:sm/aHR0cDovL2V4YW1w/bGUuY29tL2ltYWdl/cy9jdXJpb3NpdHku/anBn.png";

        assert_eq!(
            sign(&config, path).ok().as_deref(),
            Some("oKfUtW34Dvo2BGQehJFR4Nr0_rIjOtdtzJ3QFsUcXH8")
        );
    }

    #[test]
    fn negotiates_the_best_accepted_format() {
        assert_eq!(Format::negotiate(Some("image/avif,image/webp,*/*")), Format::Avif);
        assert_eq!(Format::negotiate(Some("image/webp,*/*")), Format::Webp);
        assert_eq!(Format::negotiate(None), Format::Jpeg);
    }
}
