use laravel::auth::{Access, policy};
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Area, Doctor, StoredFile};
use crate::services::heads;
use crate::services::permissions::{self, Permission};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum DelegationKind {
    /// Does everything the head may do.
    Head,
    /// Approves what the head asks for themselves.
    SecondApprover,
}

/// Lets another doctor act for the department head for a while, or approve what the head asks for themselves.
#[model]
pub struct HeadDelegation {
    pub id: Uuid,
    pub head_doctor_id: i64,
    pub delegate_doctor_id: i64,
    pub kind: DelegationKind,
    pub starts_on: Date,
    pub ends_on: Option<Date>,
    pub document_file_id: Option<Uuid>,
    pub approval_file_id: Option<Uuid>,
    pub created_by: i64,
    #[default]
    pub created_at: Timestamp,
    pub revoked_at: Option<Timestamp>,

    #[belongs_to(owner_key = "account_id")]
    pub head_doctor: BelongsTo<Doctor>,
    #[belongs_to(owner_key = "account_id")]
    pub delegate_doctor: BelongsTo<Doctor>,
    #[belongs_to]
    pub document_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to]
    pub approval_file: BelongsTo<Option<StoredFile>>,
    #[belongs_to(foreign_key = "created_by")]
    pub creator: BelongsTo<Account>,
}

pub struct HeadDelegationPolicy;

#[policy]
impl HeadDelegationPolicy {
    pub async fn appoint_head(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::AccountsDepartmentHeadManage],
            "You do not have permission to choose the department head.",
        )
        .await
    }

    /// Whoever acts as the head now may see the delegations and choose the second approver.
    pub async fn manage(account: &Account) -> laravel::Result<Access> {
        if permissions::session_area() == Area::Work && heads::acting(account.id).await?.is_some() {
            return Ok(Access::allow());
        }

        Self::delegate(account).await
    }

    /// The head themselves, but not their delegate, who could otherwise extend their own delegation.
    pub async fn delegate(account: &Account) -> laravel::Result<Access> {
        let is_head = permissions::session_area() == Area::Work
            && heads::flagged()
                .await?
                .is_some_and(|head| head.account_id == account.id);
        if is_head {
            return Ok(Access::allow());
        }

        Self::appoint_head(account).await
    }
}
