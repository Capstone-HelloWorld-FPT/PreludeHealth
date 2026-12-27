//! Runs a request once, however often the client sends it.

use laravel::db;
use laravel::str::Uuid;
use serde::Serialize;
use serde::de::DeserializeOwned;
use serde_json::Value;

use crate::models::Account;
use crate::services::refusal::Refusal;

/// Runs `work` in a transaction and remembers what it returned under the client's key. Sending the
/// same key again returns that without running `work`; when `work` fails, the key stays free.
///
/// Return ids rather than records: the outcome is stored as it is, and patient data must not be.
pub async fn once<T>(
    account: &Account,
    client_key: Uuid,
    action: &str,
    work: impl AsyncFnOnce() -> laravel::Result<T>,
) -> laravel::Result<T>
where
    T: Serialize + DeserializeOwned,
{
    let account_id = account.id;

    db::transaction(async |_| {
        // A second request with the same key waits here until the first one commits or rolls back...
        let claimed = db::query!(
            "INSERT INTO client_requests (account_id, client_key, action) VALUES ({account_id}, {client_key}, {action}) \
             ON CONFLICT DO NOTHING"
        )
        .insert()
        .await?;

        if claimed.rows_affected() == 0 {
            return earlier_outcome(account_id, client_key, action).await;
        }

        let outcome = work().await?;
        let stored = serde_json::to_value(&outcome)?;
        db::query!(
            "UPDATE client_requests SET outcome = {stored} WHERE account_id = {account_id} AND client_key = {client_key}"
        )
        .update()
        .await?;

        Ok(outcome)
    })
    .await
}

async fn earlier_outcome<T: DeserializeOwned>(account_id: i64, client_key: Uuid, action: &str) -> laravel::Result<T> {
    let outcome = db::query!(
        "SELECT outcome FROM client_requests \
         WHERE account_id = {account_id} AND client_key = {client_key} AND action = {action}"
    )
    .scalar::<Value>()
    .await?
    .ok_or_else(|| {
        Refusal::new(
            "client_key_reused",
            "This client key was already used for another action.",
        )
    })?;

    Ok(serde_json::from_value(outcome)?)
}
