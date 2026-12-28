//! Who to tell about something, and how to reach them. No text here may name a diagnosis, an exercise or a result.

use std::collections::BTreeSet;

use crate::models::Patient;
use crate::port::caregivers::{CaregiverGroup, Caregivers};
use crate::port::heads::Heads;
use crate::port::notices::{Notice, Notices};
use crate::services::care_access;

pub fn notice(kind: &'static str, title: &str, body: &str) -> Notice {
    Notice {
        kind,
        title: title.to_owned(),
        body: body.to_owned(),
    }
}

pub async fn account(account_id: i64, notice: &Notice) -> laravel::Result<()> {
    laravel::resolve::<dyn Notices>()
        .await?
        .notify(account_id, notice.clone())
        .await
}

/// Tells each account once.
pub async fn accounts(account_ids: impl IntoIterator<Item = i64>, notice: &Notice) -> laravel::Result<()> {
    for id in account_ids.into_iter().collect::<BTreeSet<_>>() {
        account(id, notice).await?;
    }

    Ok(())
}

/// Tells the head or their delegate. Does nothing while the department has neither.
pub async fn head(notice: &Notice) -> laravel::Result<()> {
    match laravel::resolve::<dyn Heads>().await?.current().await? {
        Some(head) => account(head.account_id, notice).await,
        None => Ok(()),
    }
}

/// Tells whoever decides for the patient, and the caregivers allowed to see this group. Returns whether the decider was
/// reached; if not, somebody has to phone them.
pub async fn patient_side(patient: &Patient, group: CaregiverGroup, notice: &Notice) -> laravel::Result<bool> {
    if !care_access::uses_app(patient.id).await? {
        return Ok(false);
    }

    let decider = care_access::decider_account(patient).await?;
    if let Some((id, _)) = decider {
        account(id, notice).await?;
    }
    let caregivers = laravel::resolve::<dyn Caregivers>()
        .await?
        .who_may_see(patient.id, group)
        .await?;
    accounts(caregivers, notice).await?;

    Ok(decider.is_some())
}
