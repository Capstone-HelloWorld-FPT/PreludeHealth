use std::net::IpAddr;

use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::Account;

#[model]
pub struct RefreshToken {
    pub id: i64,
    pub account_id: i64,
    pub family_id: Uuid,
    #[serde(skip)]
    pub token_hash: String,
    pub expires_at: Timestamp,
    pub revoked_at: Option<Timestamp>,
    /// The token issued when this one was rotated.
    pub replaced_by_id: Option<i64>,
    pub user_agent: Option<String>,
    pub ip_address: Option<IpAddr>,
    #[default]
    pub area: String,
    /// When this token was issued. Each refresh issues another, so a session's latest token tells when it was last used.
    pub last_active_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub account: BelongsTo<Account>,
}
