use laravel::config::filesystems::{Filesystems, S3Disk};
use laravel::config::{self, Env};

/// The disk holding private objects, such as avatars. Never hand out its URLs: serve them through a
/// handler that checks access.
pub const PRIVATE_DISK: &str = "private";

/// The same bucket, reached at the endpoint browsers use. Only for signing upload URLs: the
/// signature covers the host, and in production the backend's own endpoint is internal...
pub const PRIVATE_UPLOADS_DISK: &str = "private_uploads";

#[config::section]
fn filesystems(env: &Env) -> Filesystems {
    let mut filesystems = Filesystems::from_env(env);

    let endpoint = env.get::<String>("S3_ENDPOINT").unwrap_or_default();
    let public_endpoint = env
        .get::<String>("S3_PUBLIC_ENDPOINT")
        .filter(|endpoint| !endpoint.is_empty())
        .unwrap_or_else(|| endpoint.clone());

    filesystems.add_disk(PRIVATE_DISK, private_bucket(env, endpoint));
    filesystems.add_disk(PRIVATE_UPLOADS_DISK, private_bucket(env, public_endpoint));

    filesystems
}

fn private_bucket(env: &Env, endpoint: String) -> S3Disk {
    S3Disk::new(
        env.get::<String>("S3_PRIVATE_BUCKET")
            .unwrap_or_else(|| "prelude-private".to_owned()),
        env.get::<String>("S3_REGION").unwrap_or_else(|| "us-east-1".to_owned()),
    )
    .endpoint(endpoint)
    .credentials(
        env.get::<String>("S3_ACCESS_KEY").unwrap_or_default(),
        env.get::<String>("S3_SECRET_KEY").unwrap_or_default(),
    )
    .path_style()
}
