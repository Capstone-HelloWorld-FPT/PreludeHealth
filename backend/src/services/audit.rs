//! The log of who did what to patient data.
//!
//! Call [`Entry::record`] inside the same `db::transaction` as the change it describes: when the log
//! can't be written, the change rolls back too. Only the emergencies listed in QC-25 may use
//! [`Entry::record_urgent`], which never stops the work.
//!
//! Entries never hold the values that changed, only the names of the fields.

use std::net::IpAddr;

use laravel::db;
use laravel::model::create;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

use crate::models::{AccessLog, AccessResult, Account};

/// How many queued entries one run writes, so a long outage doesn't make a run overlap the next.
const QUEUE_BATCH: i64 = 500;

#[derive(Clone, Debug, Serialize, Deserialize, db::Json)]
pub struct Entry {
    account_id: Option<i64>,
    acting_for_id: Option<i64>,
    actor_role: String,
    action: String,
    result: AccessResult,
    patient_id: Option<Uuid>,
    episode_id: Option<Uuid>,
    entity_type: Option<String>,
    entity_id: Option<String>,
    ip_address: Option<IpAddr>,
    device: Option<String>,
    metadata: Value,
    occurred_at: Timestamp,
}

impl Entry {
    /// Something the account did just now, such as `patient.created`, in the role it acted in.
    pub fn new(account: &Account, actor_role: &str, action: &str) -> Self {
        Self {
            account_id: Some(account.id),
            ..Self::by_system(actor_role, action)
        }
    }

    /// Something no account did, such as a scheduled task or a guest's emergency report.
    pub fn by_system(actor_role: &str, action: &str) -> Self {
        Self {
            account_id: None,
            acting_for_id: None,
            actor_role: actor_role.to_owned(),
            action: action.to_owned(),
            result: AccessResult::Allowed,
            patient_id: None,
            episode_id: None,
            entity_type: None,
            entity_id: None,
            ip_address: None,
            device: None,
            metadata: json!({}),
            occurred_at: laravel::now().into(),
        }
    }

    /// Record it before opening a transaction, or the refusal rolls the entry back.
    #[must_use]
    pub fn denied(mut self) -> Self {
        self.result = AccessResult::Denied;
        self
    }

    /// The department head the account stood in for.
    #[must_use]
    pub fn acting_for(mut self, doctor_id: i64) -> Self {
        self.acting_for_id = Some(doctor_id);
        self
    }

    #[must_use]
    pub fn patient(mut self, id: Uuid) -> Self {
        self.patient_id = Some(id);
        self
    }

    #[must_use]
    pub fn episode(mut self, id: Uuid) -> Self {
        self.episode_id = Some(id);
        self
    }

    /// The record that was opened or changed, such as `("visit", visit.id)`.
    #[must_use]
    pub fn entity(mut self, kind: &str, id: impl ToString) -> Self {
        self.entity_type = Some(kind.to_owned());
        self.entity_id = Some(id.to_string());
        self
    }

    /// The names of the changed fields, never their values.
    #[must_use]
    pub fn changed(mut self, fields: &[&str]) -> Self {
        self.metadata = json!({ "changed": fields });
        self
    }

    #[must_use]
    pub fn from_client(mut self, ip_address: Option<IpAddr>, device: Option<String>) -> Self {
        self.ip_address = ip_address;
        self.device = device;
        self
    }

    /// When it really happened, for work that reached the server late.
    #[must_use]
    pub fn occurred_at(mut self, at: Timestamp) -> Self {
        self.occurred_at = at;
        self
    }

    pub async fn record(self) -> laravel::Result<()> {
        self.insert().await
    }

    /// Records an emergency without ever stopping it. An entry the log refuses is queued with its
    /// real time, and [`write_queued`] writes it later.
    pub async fn record_urgent(self) {
        // A savepoint, so a failed insert doesn't abort the caller's transaction...
        if db::transaction(async |_| self.insert().await).await.is_ok() {
            return;
        }

        // The database's message can name the patient, so only the action is logged...
        tracing::error!(action = %self.action, "The access log can't be written; queueing the entry");
        let queued = db::transaction(async |_| {
            let entry = &self;
            db::query!("INSERT INTO queued_access_logs (entry) VALUES ({entry})")
                .insert()
                .await?;

            Ok(())
        })
        .await;
        if queued.is_err() {
            tracing::error!(action = %self.action, "The access log entry can't be queued either and is lost");
        }
    }

    async fn insert(&self) -> laravel::Result<()> {
        create!(AccessLog {
            account_id: self.account_id,
            acting_for_id: self.acting_for_id,
            patient_id: self.patient_id,
            episode_id: self.episode_id,
            actor_role: &self.actor_role,
            action: &self.action,
            result: self.result,
            entity_type: self.entity_type.as_deref(),
            entity_id: self.entity_id.as_deref(),
            ip_address: self.ip_address,
            device: self.device.as_deref(),
            metadata: self.metadata.clone(),
            occurred_at: self.occurred_at,
        })
        .await?;

        Ok(())
    }
}

#[derive(db::FromRow)]
struct QueuedEntry {
    id: i64,
    entry: Entry,
}

/// Writes the entries queued by [`Entry::record_urgent`], oldest first. One that still fails stays queued.
pub async fn write_queued() -> laravel::Result<()> {
    let queued = db::query!("SELECT id, entry FROM queued_access_logs ORDER BY id LIMIT {QUEUE_BATCH}")
        .select_as::<QueuedEntry>()
        .await?;

    let mut failed = 0;
    for QueuedEntry { id, entry } in queued {
        let written = db::transaction(async |_| {
            db::query!("DELETE FROM queued_access_logs WHERE id = {id}")
                .delete()
                .await?;
            entry.insert().await
        })
        .await;
        failed += i32::from(written.is_err());
    }
    if failed > 0 {
        tracing::error!(failed, "Queued access log entries still can't be written");
    }

    Ok(())
}
