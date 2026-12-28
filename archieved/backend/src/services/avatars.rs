use std::io::Cursor;
use std::time::{Duration, SystemTime};

use image::codecs::jpeg::JpegEncoder;
use image::imageops::FilterType;
use image::{DynamicImage, ImageReader, Limits, Rgb, RgbImage};
use laravel::storage;
use laravel::stream::TryStreamExt;
use laravel::task;
use rand::RngExt;

use crate::config::filesystems::PRIVATE_DISK;
use crate::models::Account;

pub const MAX_UPLOAD_BYTES: u64 = 5 * 1024 * 1024;

/// Upload URLs live 5 minutes; an hour leaves room for a slow upload and its confirmation.
pub const STALE_UPLOAD_AGE: Duration = Duration::from_hours(1);

const STAGING_DIRECTORY: &str = "avatar-uploads";

const SIZE: u32 = 512;
const QUALITY: u8 = 85;
const MAX_SOURCE_SIDE: u32 = 8_000;
const MAX_DECODE_BYTES: u64 = 256 * 1024 * 1024;

/// Where the browser uploads the raw file. Random, so one presigned URL can't overwrite another...
pub fn staging_key(account: &Account) -> String {
    format!("{}{}", staging_prefix(account), random_name())
}

/// Whether `key` is a staging key `staging_key` could have issued to this account, and nothing else.
pub fn is_staging_key_of(account: &Account, key: &str) -> bool {
    key.strip_prefix(&staging_prefix(account))
        .is_some_and(|name| name.len() == 32 && name.bytes().all(|byte| byte.is_ascii_hexdigit()))
}

/// Random rather than the account id, so an old avatar URL never shows a newer image...
pub fn stored_key(account: &Account) -> String {
    format!("avatars/{}/{}.jpg", account.id, random_name())
}

/// Deletes uploads the browser never confirmed with `PUT /api/profile/avatar`.
pub async fn prune_stale_uploads() -> laravel::Result<()> {
    prune_uploads_older_than(STALE_UPLOAD_AGE).await
}

pub async fn prune_uploads_older_than(age: Duration) -> laravel::Result<()> {
    let disk = storage::disk(PRIVATE_DISK)?;
    let keys: Vec<String> = disk.all_files(STAGING_DIRECTORY).try_collect().await?;

    for key in keys {
        let modified = disk.last_modified(&key).await?.unwrap_or(SystemTime::UNIX_EPOCH);
        if modified.elapsed().is_ok_and(|elapsed| elapsed >= age) {
            disk.delete(&key).await?;
        }
    }

    Ok(())
}

/// Crops an uploaded image to a 512px square JPEG. Re-encoding drops EXIF (such as GPS) and
/// anything hidden after the pixels, so only what we produce reaches storage.
pub async fn normalize(original: Vec<u8>) -> laravel::Result<Option<Vec<u8>>> {
    Ok(task::spawn_blocking(move || encode(&original).ok()).await?)
}

fn encode(original: &[u8]) -> image::ImageResult<Vec<u8>> {
    let mut limits = Limits::default();
    limits.max_image_width = Some(MAX_SOURCE_SIDE);
    limits.max_image_height = Some(MAX_SOURCE_SIDE);
    limits.max_alloc = Some(MAX_DECODE_BYTES);

    let mut reader = ImageReader::new(Cursor::new(original)).with_guessed_format()?;
    reader.limits(limits);

    let square = reader.decode()?.resize_to_fill(SIZE, SIZE, FilterType::Lanczos3);

    let mut jpeg = Vec::new();
    JpegEncoder::new_with_quality(&mut jpeg, QUALITY).encode_image(&on_white(&square))?;

    Ok(jpeg)
}

/// JPEG has no alpha: blend transparent pixels onto white rather than whatever colour they hide...
fn on_white(image: &DynamicImage) -> RgbImage {
    let rgba = image.to_rgba8();

    RgbImage::from_fn(rgba.width(), rgba.height(), |x, y| {
        let [r, g, b, a] = rgba.get_pixel(x, y).0;
        let blend = |channel: u8| {
            let mixed = (u16::from(channel) * u16::from(a) + 255 * (255 - u16::from(a))) / 255;
            u8::try_from(mixed).unwrap_or(u8::MAX)
        };

        Rgb([blend(r), blend(g), blend(b)])
    })
}

fn staging_prefix(account: &Account) -> String {
    format!("{STAGING_DIRECTORY}/{}/", account.id)
}

fn random_name() -> String {
    let mut bytes = [0u8; 16];
    rand::rng().fill(&mut bytes);
    hex::encode(bytes)
}
