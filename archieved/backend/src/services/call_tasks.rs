//! Phone calls the reception still has to make, for patients the application can't reach in time.

use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;

use crate::models::{Account, CallTask, CallTaskKind};
use crate::services::care_access::Actor;
use crate::services::people::{PatientRef, People};

/// What the call is about.
#[derive(Clone, Copy, Debug, Default)]
pub struct Subject {
    pub episode_id: Option<Uuid>,
    pub visit_id: Option<Uuid>,
    pub therapy_session_id: Option<Uuid>,
}

impl Subject {
    pub fn episode(id: Uuid) -> Self {
        Self {
            episode_id: Some(id),
            ..Self::default()
        }
    }

    pub fn visit(id: Uuid) -> Self {
        Self {
            visit_id: Some(id),
            ..Self::default()
        }
    }

    pub fn session(id: Uuid) -> Self {
        Self {
            therapy_session_id: Some(id),
            ..Self::default()
        }
    }
}

#[derive(Serialize)]
pub struct CallTaskView {
    id: Uuid,
    patient: PatientRef,
    kind: CallTaskKind,
    episode_id: Option<Uuid>,
    visit_id: Option<Uuid>,
    therapy_session_id: Option<Uuid>,
    created_at: Timestamp,
    result: Option<String>,
    done_at: Option<Timestamp>,
}

pub async fn views(tasks: Vec<CallTask>) -> laravel::Result<Vec<CallTaskView>> {
    let people = People::load([], tasks.iter().map(|it| it.patient_id)).await?;

    tasks
        .into_iter()
        .map(|task| {
            Ok(CallTaskView {
                patient: people.patient(task.patient_id)?,
                id: task.id,
                kind: task.kind,
                episode_id: task.episode_id,
                visit_id: task.visit_id,
                therapy_session_id: task.therapy_session_id,
                created_at: task.created_at,
                result: task.result,
                done_at: task.done_at,
            })
        })
        .collect()
}

/// The reception called and writes how it went.
pub async fn complete(
    account: &Account,
    actor: Actor,
    mut task: CallTask,
    result: String,
) -> laravel::Result<CallTask> {
    if task.done_at.is_some() {
        return Ok(task);
    }

    db::transaction(async |_| {
        update!(task {
            result: result,
            done_at: laravel::now(),
            done_by: account.id,
        })
        .await?;
        actor
            .entry(account, "CONTACT_ATTEMPT_RECORDED")
            .patient(task.patient_id)
            .entity("call_task", task.id)
            .record()
            .await?;

        Ok(task)
    })
    .await
}

/// Adds the call, unless the same one is still open.
pub async fn add(patient_id: Uuid, kind: CallTaskKind, about: Subject) -> laravel::Result<()> {
    let is_open = open(kind, about)
        .filter(CallTask::patient_id.eq(patient_id))
        .exists()
        .await?;
    if is_open {
        return Ok(());
    }

    create!(CallTask {
        patient_id: patient_id,
        kind: kind,
        episode_id: about.episode_id,
        visit_id: about.visit_id,
        therapy_session_id: about.therapy_session_id,
    })
    .await?;

    Ok(())
}

/// Closes the call because its reason is gone.
pub async fn finish(kind: CallTaskKind, about: Subject, account: &Account) -> laravel::Result<()> {
    let tasks = open(kind, about);
    update!(tasks {
        done_at: laravel::now(),
        done_by: account.id,
    })
    .await?;

    Ok(())
}

/// Closes every call about a booking that no longer stands. Without an account, the system closes them.
pub async fn finish_all(about: Subject, account_id: Option<i64>) -> laravel::Result<()> {
    let tasks = open_about(about);
    update!(tasks {
        done_at: laravel::now(),
        done_by: account_id,
    })
    .await?;

    Ok(())
}

fn open(kind: CallTaskKind, about: Subject) -> db::Builder<CallTask> {
    open_about(about).filter(CallTask::kind.eq(kind))
}

fn open_about(about: Subject) -> db::Builder<CallTask> {
    let tasks = CallTask::query().filter(CallTask::done_at.is_null());

    match (about.visit_id, about.therapy_session_id, about.episode_id) {
        (Some(visit), _, _) => tasks.filter(CallTask::visit_id.eq(visit)),
        (None, Some(session), _) => tasks.filter(CallTask::therapy_session_id.eq(session)),
        (None, None, Some(episode)) => tasks.filter(CallTask::episode_id.eq(episode)),
        (None, None, None) => tasks.filter(
            CallTask::visit_id.is_null() & CallTask::therapy_session_id.is_null() & CallTask::episode_id.is_null(),
        ),
    }
}
