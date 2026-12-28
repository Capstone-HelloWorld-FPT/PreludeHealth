use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::Account;

/// An encrypted file in private storage. `key_ref` names the key that opens it.
#[model]
pub struct StoredFile {
    pub id: Uuid,
    pub kind: String,
    #[serde(skip)]
    pub object_key: String,
    pub mime_type: String,
    pub size_bytes: i64,
    pub sha256: String,
    #[serde(skip)]
    pub key_ref: String,
    pub uploaded_by: Option<i64>,
    #[default]
    pub created_at: Timestamp,
    pub deleted_at: Option<Timestamp>,

    #[belongs_to(foreign_key = "uploaded_by")]
    pub uploader: BelongsTo<Option<Account>>,
}
