use laravel::http::Created;
use laravel::prelude::*;
use laravel::str::Uuid;
use serde_json::{Value, json};

use crate::models::{Account, Proposal, ProposalStatus};
use crate::services::care_access::{self, Party};
use crate::services::cases::{self, Case};
use crate::services::permissions::Permission;
use crate::services::proposals::decisions::{self, Decision};
use crate::services::proposals::sending::{self, NewProposal};
use crate::services::{pages, proposals};

#[laravel::query]
pub struct ProposalQuery {
    pub status: Option<ProposalStatus>,
    pub episode_id: Option<Uuid>,
    pub limit: Option<u64>,
}

/// For the main doctor, everything sent about their patients; for a therapist, what they sent about theirs.
pub async fn index(
    Authenticated(account): Authenticated<Account>,
    Query(query): Query<ProposalQuery>,
) -> laravel::Result<Json<Value>> {
    let (decides, sends) = (
        care_access::holds(&account, Permission::PatientsProposalsDecide).await?,
        care_access::holds(&account, Permission::PatientsProposalsSend).await?,
    );
    if !decides {
        care_access::require_permission(&account, Permission::PatientsProposalsSend).await?;
    }
    let as_doctor = if decides {
        cases::ids_as_doctor(account.id).await?
    } else {
        Vec::new()
    };
    let as_therapist = if sends {
        cases::ids_as_therapist(account.id).await?
    } else {
        Vec::new()
    };
    let mut proposals = Proposal::query().filter(
        Proposal::episode_id.is_in(as_doctor)
            | (Proposal::episode_id.is_in(as_therapist) & Proposal::therapist_id.eq(account.id)),
    );
    if let Some(status) = query.status {
        proposals = proposals.filter(Proposal::status.eq(status));
    }
    if let Some(episode) = query.episode_id {
        proposals = proposals.filter(Proposal::episode_id.eq(episode));
    }
    let page = proposals
        .order_by(Proposal::created_at.desc())
        .order_by(Proposal::id.desc())
        .cursor_paginate(pages::size(query.limit))
        .await?;
    let (proposals, next_cursor) = pages::split(page);

    Ok(Json(
        json!({ "proposals": proposals::views(proposals).await?, "next_cursor": next_cursor }),
    ))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Params(episode_id): Params<Uuid>,
    Valid(input): Valid<NewProposal>,
) -> laravel::Result<Created<Value>> {
    let mut case = Case::load(episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::Therapist(Permission::PatientsProposalsSend)],
            ("treatment_episode", episode_id),
        )
        .await?;
    let proposal = Box::pin(sending::send(&account, actor, &mut case, input)).await?;

    Ok(Created(json!({ "proposal": proposals::view(proposal).await? })))
}

pub async fn decide(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<Decision>,
) -> laravel::Result<Json<Value>> {
    let proposal = Proposal::find_or_fail(id).await?;
    let mut case = Case::load(proposal.episode_id).await?;
    let actor = case
        .require(
            &account,
            &[Party::MainDoctor(Permission::PatientsProposalsDecide)],
            ("proposal", id),
        )
        .await?;
    let mut proposal = Box::pin(decisions::decide(&account, actor, &mut case, id, input)).await?;
    proposal.refresh().await?;

    Ok(Json(json!({
        "examination_id": proposal.clinical_record_id,
        "draft_id": proposal.draft_id,
        "proposal": proposals::view(proposal).await?,
    })))
}
