use laravel::db;
use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::models::{Account, Doctor, HeadDelegation, HeadDelegationPolicy};
use crate::services::audit::Entry;
use crate::services::heads;

#[laravel::input]
#[validate(authorize(HeadDelegationPolicy::appoint_head))]
pub struct AppointHead {
    #[validate(required)]
    pub doctor_id: i64,
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<AppointHead>,
) -> laravel::Result<Json<Value>> {
    let head = db::transaction(async |_| {
        let previous = Doctor::query()
            .filter(Doctor::is_department_head.eq(true))
            .lock_for_update()
            .first()
            .await?;
        let Some(mut doctor) = Doctor::find(input.doctor_id).await? else {
            invalid!(doctor_id => "The selected doctor doesn't exist.");
        };

        if !doctor.is_department_head {
            if !heads::may_be_head(&doctor).await? {
                invalid!(doctor_id => "The head must work full time and be licensed for rehabilitation, with 36 months of practice.");
            }
            if let Some(mut previous) = previous {
                revoke_delegations(&account, previous.account_id).await?;
                update!(previous { is_department_head: false }).await?;
            }
            update!(doctor { is_department_head: true }).await?;
            Entry::new(&account, "admin", "department_head.changed")
                .entity("doctor", doctor.account_id)
                .record()
                .await?;
        }

        Account::find_or_fail(doctor.account_id).await
    })
    .await?;

    Ok(Json(
        json!({ "head": { "id": head.id, "full_name": head.full_name() } }),
    ))
}

/// A former head's delegates can't keep powers the head no longer has.
async fn revoke_delegations(account: &Account, head_id: i64) -> laravel::Result<()> {
    let today = heads::today()?;
    let running = HeadDelegation::query()
        .filter(
            HeadDelegation::head_doctor_id.eq(head_id)
                & HeadDelegation::revoked_at.is_null()
                & (HeadDelegation::ends_on.is_null() | HeadDelegation::ends_on.ge(today)),
        )
        .get()
        .await?;
    for mut delegation in running {
        update!(delegation {
            revoked_at: laravel::now()
        })
        .await?;
        Entry::new(account, "admin", "head_delegation.revoked")
            .entity("head_delegation", delegation.id)
            .record()
            .await?;
    }

    Ok(())
}
