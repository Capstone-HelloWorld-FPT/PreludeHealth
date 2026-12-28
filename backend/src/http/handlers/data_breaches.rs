use laravel::http::Created;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{Account, DataBreach, Doctor, Therapist};
use crate::services::care_access;
use crate::services::data_breaches::{self, BreachProgress, NewBreach};
use crate::services::people::{AccountRef, People};
use crate::services::permissions::{self, Permission, PermissionContext};

#[derive(Serialize)]
struct BreachView {
    id: Uuid,
    detected_at: Timestamp,
    is_attack: bool,
    data_kinds: String,
    affected_count: Option<i32>,
    consequences: Option<String>,
    actions_taken: Option<String>,
    reported_by: AccountRef,
    authority_due_at: Timestamp,
    attack_due_at: Option<Timestamp>,
    attack_reported_at: Option<Timestamp>,
    authority_notified_at: Option<Timestamp>,
    patients_notified_at: Option<Timestamp>,
    resolved_at: Option<Timestamp>,
    breach_level: Option<String>,
    concluded_at: Option<Timestamp>,
}

impl BreachView {
    fn new(breach: DataBreach, people: &People) -> laravel::Result<Self> {
        Ok(Self {
            reported_by: people.account(breach.reported_by)?,
            authority_due_at: breach.authority_due_at(),
            attack_due_at: breach.attack_due_at(),
            id: breach.id,
            detected_at: breach.detected_at,
            is_attack: breach.is_attack,
            data_kinds: breach.data_kinds,
            affected_count: breach.affected_count,
            consequences: breach.consequences,
            actions_taken: breach.actions_taken,
            attack_reported_at: breach.attack_reported_at,
            authority_notified_at: breach.authority_notified_at,
            patients_notified_at: breach.patients_notified_at,
            resolved_at: breach.resolved_at,
            breach_level: breach.severity,
            concluded_at: breach.concluded_at,
        })
    }

    async fn one(breach: DataBreach) -> laravel::Result<Value> {
        let people = People::load([breach.reported_by], []).await?;

        Ok(json!({ "breach": Self::new(breach, &people)? }))
    }
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    follower_role(&account).await?.or_abort(403)?;

    let breaches = DataBreach::query()
        .order_by(DataBreach::detected_at.desc())
        .get()
        .await?;
    let people = People::load(breaches.iter().map(|it| it.reported_by), []).await?;
    let breaches: Vec<BreachView> = breaches
        .into_iter()
        .map(|breach| BreachView::new(breach, &people))
        .collect::<laravel::Result<_>>()?;

    Ok(Json(json!({ "breaches": breaches })))
}

pub async fn store(
    Authenticated(account): Authenticated<Account>,
    Valid(input): Valid<NewBreach>,
) -> laravel::Result<Created<Value>> {
    let role = reporter_role(&account).await?.or_abort(403)?;
    if input.detected_at > laravel::now().timestamp() {
        invalid!(detected_at => "The detection time can't be in the future.");
    }

    let breach = data_breaches::record(&account, role, input).await?;

    Ok(Created(BreachView::one(breach).await?))
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(id): Params<Uuid>,
    Valid(input): Valid<BreachProgress>,
) -> laravel::Result<Json<Value>> {
    let role = follower_role(&account).await?.or_abort(403)?;
    // Only the head concludes how serious it is...
    if !input.breach_level.is_missing() && role != "department_head" {
        laravel::abort!(403);
    }

    let breach = DataBreach::find_or_fail(id).await?;
    let breach = data_breaches::update(&account, role, breach, input).await?;

    Ok(Json(BreachView::one(breach).await?))
}

async fn follower_role(account: &Account) -> laravel::Result<Option<&'static str>> {
    if care_access::head(account).await?.is_some() {
        return Ok(Some("department_head"));
    }

    Ok(holds(account, Permission::DataBreachesManage).await?.then_some("admin"))
}

/// Any member of staff who notices a leak must report it at once.
async fn reporter_role(account: &Account) -> laravel::Result<Option<&'static str>> {
    if Doctor::find(account.id).await?.is_some() {
        return Ok(Some("doctor"));
    }
    if Therapist::find(account.id).await?.is_some() {
        return Ok(Some("therapist"));
    }
    if holds(account, Permission::DataBreachesManage).await? {
        return Ok(Some("admin"));
    }

    Ok(holds(account, Permission::DataBreachesReport).await?.then_some("staff"))
}

async fn holds(account: &Account, permission: Permission) -> laravel::Result<bool> {
    permissions::check(account, permission, &PermissionContext::global()).await
}
