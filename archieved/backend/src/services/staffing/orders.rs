use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use super::candidates;
use super::therapists::{end, open_assignment};
use crate::models::{
    Account, Assignment, OrderKind, OrderStatus, Therapist, TherapyOrder, TherapyType, TreatmentEpisode,
};
use crate::port::examinations::Examinations;
use crate::services::care_access::Actor;
use crate::services::cases::{self, Case};
use crate::services::notify::{self, notice};
use crate::services::people::{AccountRef, PatientRef, People};
use crate::services::refusal::Refusal;
use crate::services::settings::number_if_set;
use crate::services::skills::Skill;
use crate::services::{bookings, client_requests, clinic_time, roadmaps};

#[laravel::input]
#[validate(authenticated)]
pub struct NewOrder {
    pub client_key: Uuid,
    pub kind: OrderKind,
    pub skill: Skill,
    #[validate(min_value(1))]
    pub session_count: Option<i16>,
    pub preferred_therapist_id: Option<i64>,
}

#[derive(Serialize)]
pub struct OrderView {
    id: Uuid,
    episode_id: Uuid,
    patient: PatientRef,
    kind: OrderKind,
    skill: Skill,
    session_count: Option<i16>,
    preferred_therapist: Option<AccountRef>,
    status: OrderStatus,
    therapist: Option<AccountRef>,
    created_at: Timestamp,
}

pub async fn view(order: TherapyOrder) -> laravel::Result<OrderView> {
    views(vec![order]).await?.pop().or_abort(404)
}

pub async fn views(orders: Vec<TherapyOrder>) -> laravel::Result<Vec<OrderView>> {
    let episodes = TreatmentEpisode::find_many(orders.iter().map(|it| it.episode_id).collect::<Vec<_>>()).await?;
    let mut therapists = Vec::with_capacity(orders.len());
    for order in &orders {
        therapists.push(therapist_of(order).await?);
    }
    let accounts = orders.iter().filter_map(|it| it.preferred_therapist_id);
    let people = People::load(
        accounts.chain(therapists.iter().copied().flatten()),
        episodes.iter().map(|it| it.patient_id),
    )
    .await?;

    orders
        .into_iter()
        .zip(therapists)
        .map(|(order, therapist)| {
            let episode = episodes.iter().find(|it| it.id == order.episode_id).or_abort(404)?;

            Ok(OrderView {
                patient: people.patient(episode.patient_id)?,
                preferred_therapist: people.optional_account(order.preferred_therapist_id)?,
                therapist: people.optional_account(therapist)?,
                id: order.id,
                episode_id: order.episode_id,
                kind: order.kind,
                skill: order.skill.into(),
                session_count: order.session_count,
                status: order.status,
                created_at: order.created_at,
            })
        })
        .collect()
}

/// Whoever is responsible now, or was when the order ended.
async fn therapist_of(order: &TherapyOrder) -> laravel::Result<Option<i64>> {
    let assignment = if order.status == OrderStatus::Assigned {
        open_assignment(order).await?
    } else {
        Assignment::query()
            .filter(Assignment::order_id.eq(order.id))
            .order_by(Assignment::started_at.desc())
            .first()
            .await?
    };

    Ok(assignment.and_then(|it| it.therapist_id))
}

pub async fn create(
    account: &Account,
    actor: Actor,
    case: &mut Case,
    input: NewOrder,
) -> laravel::Result<TherapyOrder> {
    if let Some(preferred) = input.preferred_therapist_id
        && (Therapist::find(preferred).await?.is_none() || case.patient.account_id == Some(preferred))
    {
        invalid!(preferred_therapist_id => "Choose a therapist of the clinic.");
    }

    let id = client_requests::once(account, input.client_key, "therapy_order.create", async || {
        case.lock().await?;
        case.require_active()?;
        let examination = laravel::resolve::<dyn Examinations>()
            .await?
            .latest(case.episode.id)
            .await?;
        if examination.is_none() {
            return Err(Refusal::new("missing_data", "The patient has no diagnosis yet.").into());
        }
        let roadmap = roadmaps::approved_version(case.episode.id).await?;
        if input.kind == OrderKind::Therapy && roadmap.is_none() {
            return Err(Refusal::new("roadmap_not_approved", "Approve a roadmap first.").into());
        }

        let order = create!(TherapyOrder {
            episode_id: case.episode.id,
            doctor_id: account.id,
            roadmap_version_id: roadmap.map(|it| it.id),
            kind: input.kind,
            skill: TherapyType::from(input.skill),
            session_count: input.session_count,
            preferred_therapist_id: input.preferred_therapist_id,
            status: OrderStatus::Waiting,
        })
        .await?;
        log(account, actor, case, "THERAPY_ORDERED", &order).await?;
        if candidates::for_order(&order, &case.patient).await?.is_empty() {
            tell_nobody_is_free(order.episode_id).await?;
        }

        Ok(order.id)
    })
    .await?;

    TherapyOrder::find_or_fail(id).await
}

/// Ends the therapist's part and frees the booked slots. What was done stays.
pub async fn cancel(account: &Account, actor: Actor, case: &mut Case, order_id: Uuid) -> laravel::Result<()> {
    db::transaction(async |_| {
        case.lock().await?;
        let mut order = TherapyOrder::find_or_fail(order_id).await?;
        match order.status {
            OrderStatus::Cancelled => return Ok(()),
            OrderStatus::Completed => {
                return Err(Refusal::new("wrong_state", "This order is already finished.").into());
            }
            OrderStatus::Waiting | OrderStatus::Assigned => {}
        }

        let assignment = open_assignment(&order).await?;
        let was_assigned = order.status == OrderStatus::Assigned;
        update!(order {
            status: OrderStatus::Cancelled,
            ended_at: laravel::now(),
        })
        .await?;
        log(account, actor, case, "THERAPY_ORDER_CANCELLED", &order).await?;
        bookings::stop_sessions_of(case, &order, account).await?;

        // The same therapist may treat the patient for another order of this skill...
        let is_still_needed = TherapyOrder::query()
            .filter(TherapyOrder::episode_id.eq(order.episode_id) & TherapyOrder::skill.eq(order.skill))
            .filter(TherapyOrder::kind.eq(order.kind) & TherapyOrder::status.eq(OrderStatus::Assigned))
            .exists()
            .await?;
        if let Some(assignment) = assignment
            && was_assigned
            && !is_still_needed
        {
            end(account, actor, case, assignment, "Bác sĩ hủy chỉ định").await?;
        }

        Ok(())
    })
    .await
}

pub(super) async fn log(
    account: &Account,
    actor: Actor,
    case: &Case,
    action: &str,
    order: &TherapyOrder,
) -> laravel::Result<()> {
    actor
        .entry(account, action)
        .patient(case.patient.id)
        .episode(case.episode.id)
        .entity("therapy_order", order.id)
        .record()
        .await
}

async fn tell_nobody_is_free(episode_id: Uuid) -> laravel::Result<()> {
    let news = notice(
        "therapy_order.waiting",
        "Chưa có KTV phù hợp",
        "Một chỉ định đang chờ KTV. Mở ứng dụng để chỉnh chỉ định hoặc thời gian.",
    );

    match cases::main_doctor_id(episode_id).await? {
        Some(doctor) => notify::account(doctor, &news).await,
        None => Ok(()),
    }
}

/// Tells the main doctor once about each order that has waited for a therapist longer than the clinic allows.
pub async fn remind_waiting() -> laravel::Result<()> {
    let Some(days) = number_if_set("waitlist_days").await? else {
        return Ok(());
    };
    let last_day = clinic_time::today().minus(days.days());
    let waiting = TherapyOrder::query()
        .filter(TherapyOrder::status.eq(OrderStatus::Waiting) & TherapyOrder::waiting_reminded_at.is_null())
        .filter(TherapyOrder::created_at.lt(clinic_time::start_of(last_day)?))
        .get()
        .await?;

    for mut order in waiting {
        db::transaction(async |_| {
            update!(order {
                waiting_reminded_at: laravel::now(),
            })
            .await?;
            tell_nobody_is_free(order.episode_id).await
        })
        .await?;
    }

    Ok(())
}
