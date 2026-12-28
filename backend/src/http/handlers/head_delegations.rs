use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::models::{Account, DelegationKind, Doctor, HeadDelegation, HeadDelegationPolicy};
use crate::port::files::Files;
use crate::services::audit::Entry;
use crate::services::heads;
use crate::services::refusal::Refusal;

#[laravel::input]
#[validate(authorize(HeadDelegationPolicy::manage))]
pub struct StoreDelegation {
    #[validate(required)]
    pub delegate_id: i64,
    pub kind: DelegationKind,
    #[validate(required)]
    pub starts_on: Date,
    pub ends_on: Option<Date>,
    pub document_file_id: Option<Uuid>,
    pub approval_file_id: Option<Uuid>,
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    account.authorize(HeadDelegationPolicy::manage, ()).await?;

    let delegations = HeadDelegation::query()
        .order_by(HeadDelegation::starts_on.desc())
        .order_by(HeadDelegation::id.desc())
        .get()
        .await?;
    let mut items = Vec::with_capacity(delegations.len());
    for delegation in delegations {
        items.push(shown(delegation).await?);
    }

    Ok(Json(json!({ "delegations": items })))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    files: Inject<dyn Files>,
    Valid(input): Valid<StoreDelegation>,
) -> laravel::Result<Created<Value>> {
    authorize_kind(&account, input.kind).await?;
    check_dates(&input)?;
    check_files(&input, &account, &*files).await?;

    let delegation = db::transaction(async |_| {
        // Locked, so two requests can't both find the same days free...
        let Some(head) = Doctor::query()
            .filter(Doctor::is_department_head.eq(true))
            .lock_for_update()
            .first()
            .await?
        else {
            return Err(Refusal::new("wrong_state", "The clinic has no department head yet.").into());
        };
        check_delegate(&input, &head).await?;
        check_overlap(&input).await?;
        check_absence(&input, &head).await?;

        let delegation = create!(HeadDelegation {
            head_doctor_id: head.account_id,
            delegate_doctor_id: input.delegate_id,
            kind: input.kind,
            starts_on: input.starts_on,
            ends_on: input.ends_on,
            document_file_id: input.document_file_id,
            approval_file_id: input.approval_file_id,
            created_by: account.id,
        })
        .await?;
        log(&account, &delegation, "head_delegation.created").await?;

        Ok(delegation)
    })
    .await?;

    Ok(Created(json!({ "delegation": shown(delegation).await? })))
}

pub async fn destroy(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
) -> laravel::Result<NoContent> {
    account.authorize(HeadDelegationPolicy::manage, ()).await?;
    let mut delegation = HeadDelegation::find_or_fail(id).await?;
    authorize_kind(&account, delegation.kind).await?;

    if delegation.revoked_at.is_none() {
        db::transaction(async |_| {
            update!(delegation {
                revoked_at: laravel::now()
            })
            .await?;

            log(&account, &delegation, "head_delegation.revoked").await
        })
        .await?;
    }

    Ok(NoContent)
}

async fn authorize_kind(account: &Account, kind: DelegationKind) -> laravel::Result<()> {
    match kind {
        DelegationKind::Head => account.authorize(HeadDelegationPolicy::delegate, ()).await,
        DelegationKind::SecondApprover => Ok(()),
    }
}

fn check_dates(input: &StoreDelegation) -> laravel::Result<()> {
    match input.ends_on {
        None if input.kind == DelegationKind::Head => {
            invalid!(ends_on => "Standing in for the head needs a last day.");
        }
        Some(last_day) if last_day < input.starts_on || last_day < heads::today()? => {
            invalid!(ends_on => "The last day must be today or later, and not before the first day.");
        }
        _ => Ok(()),
    }
}

async fn check_files(input: &StoreDelegation, account: &Account, files: &dyn Files) -> laravel::Result<()> {
    if input.kind == DelegationKind::Head && input.document_file_id.is_none() {
        invalid!(document_file_id => "Standing in for the head needs a photo of the signed document.");
    }
    for (field, file) in [
        ("document_file_id", input.document_file_id),
        ("approval_file_id", input.approval_file_id),
    ] {
        if let Some(id) = file
            && !files.is_usable(id, "delegation_document", account.id).await?
        {
            invalid!(field.to_owned() => "This file can't be used.");
        }
    }

    Ok(())
}

async fn check_delegate(input: &StoreDelegation, head: &Doctor) -> laravel::Result<()> {
    let Some(delegate) = Doctor::find(input.delegate_id).await? else {
        invalid!(delegate_id => "The selected doctor doesn't exist.");
    };
    if delegate.account_id == head.account_id {
        invalid!(delegate_id => "The head can't stand in for themselves.");
    }
    if !heads::may_stand_in(&delegate).await? {
        invalid!(delegate_id => "The doctor needs an active account, a valid licence for rehabilitation and 36 months of practice.");
    }

    Ok(())
}

async fn check_overlap(input: &StoreDelegation) -> laravel::Result<()> {
    let taken = HeadDelegation::query()
        .filter(
            HeadDelegation::kind.eq(input.kind)
                & HeadDelegation::revoked_at.is_null()
                & HeadDelegation::starts_on.le(input.ends_on.unwrap_or(Date::MAX))
                & (HeadDelegation::ends_on.is_null() | HeadDelegation::ends_on.ge(input.starts_on)),
        )
        .exists()
        .await?;
    if taken {
        return Err(Refusal::new("wrong_state", "Somebody already holds this for some of those days.").into());
    }

    Ok(())
}

async fn check_absence(input: &StoreDelegation, head: &Doctor) -> laravel::Result<()> {
    let (DelegationKind::Head, Some(last_day), None) = (input.kind, input.ends_on, input.approval_file_id) else {
        return Ok(());
    };
    let absence = heads::absence(head.account_id, input.starts_on, last_day).await?;
    if heads::length(absence) >= heads::LONG_ABSENCE_DAYS {
        return Err(Refusal::new(
            "approval_document_missing",
            "An absence of 90 days or more needs a written approval.",
        )
        .into());
    }

    Ok(())
}

async fn log(account: &Account, delegation: &HeadDelegation, action: &str) -> laravel::Result<()> {
    let acting_for = heads::acting(account.id).await?.and_then(|head| head.acting_for_id);
    let role = if account.id == delegation.head_doctor_id || acting_for.is_some() {
        "doctor"
    } else {
        "admin"
    };
    let mut entry = Entry::new(account, role, action).entity("head_delegation", delegation.id);
    if let Some(head_id) = acting_for {
        entry = entry.acting_for(head_id);
    }

    entry.record().await
}

async fn shown(delegation: HeadDelegation) -> laravel::Result<Value> {
    let delegate = Account::find_or_fail(delegation.delegate_doctor_id).await?;

    Ok(json!({
        "id": delegation.id,
        "delegate": { "id": delegate.id, "full_name": delegate.full_name() },
        "kind": delegation.kind,
        "starts_on": delegation.starts_on,
        "ends_on": delegation.ends_on,
        "document_file_id": delegation.document_file_id,
        "approval_file_id": delegation.approval_file_id,
        "revoked_at": delegation.revoked_at,
    }))
}
