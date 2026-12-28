use std::collections::BTreeMap;

use laravel::db;
use laravel::model::create;
use laravel::prelude::*;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::models::{Account, ClinicSetting, ClinicSettingPolicy};
use crate::services::audit::Entry;
use crate::services::heads;
use crate::services::settings::{self, Definition, Owner};

#[laravel::input]
#[validate(authorize(ClinicSettingPolicy::view_any))]
pub struct SaveSetting {
    pub value: Value,
    #[validate(max_length(500))]
    pub reason: Option<String>,
}

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Value>> {
    account.authorize(ClinicSettingPolicy::view_any, ()).await?;

    let saved = settings::all_latest().await?;
    let changers: Vec<i64> = saved.values().map(|version| version.changed_by).collect();
    let names: BTreeMap<i64, String> = Account::query()
        .filter(Account::id.is_in(changers))
        .get()
        .await?
        .into_iter()
        .map(|account| (account.id, account.full_name()))
        .collect();
    let items: Vec<Value> = settings::ALL
        .iter()
        .map(|definition| shown(definition, saved.get(definition.key), &names))
        .collect();

    Ok(Json(json!({ "settings": items })))
}

pub async fn update(
    Authenticated(account): Authenticated<Account>,
    Params(key): Params<String>,
    Valid(input): Valid<SaveSetting>,
) -> laravel::Result<Json<Value>> {
    let definition = Definition::find(&key).or_abort(404)?;
    match definition.owner {
        Owner::DepartmentHead => account.authorize(ClinicSettingPolicy::update_clinical, ()).await?,
        Owner::Admin => account.authorize(ClinicSettingPolicy::update_technical, ()).await?,
    }
    if let Some(problem) = definition.problem(&input.value) {
        invalid!(value => problem);
    }

    let saved = db::transaction(async |_| save(&account, definition, input).await).await?;
    let changer = Account::find_or_fail(saved.changed_by).await?;
    let names = [(changer.id, changer.full_name())].into();

    Ok(Json(json!({ "setting": shown(definition, Some(&saved), &names) })))
}

async fn save(account: &Account, definition: &Definition, input: SaveSetting) -> laravel::Result<ClinicSetting> {
    // One save of a setting at a time, or two could take the same version number...
    db::query!("SELECT pg_advisory_xact_lock(hashtext({definition.key}))")
        .statement()
        .await?;
    let latest = settings::latest(definition.key).await?;
    let version_no = match latest {
        Some(latest) if latest.value == input.value && latest.reason == input.reason => return Ok(latest),
        Some(latest) => latest.version_no + 1,
        None => 1,
    };
    if input.reason.is_none() && (version_no > 1 || definition.default().is_some()) {
        invalid!(reason => "Changing a value that is in force needs a reason.");
    }

    let saved = create!(ClinicSetting {
        setting_key: definition.key,
        version_no,
        value: input.value,
        reason: input.reason,
        changed_by: account.id,
    })
    .await?;
    log(account, definition).await?;

    Ok(saved)
}

async fn log(account: &Account, definition: &Definition) -> laravel::Result<()> {
    let role = match definition.owner {
        Owner::DepartmentHead => "doctor",
        Owner::Admin => "admin",
    };
    let mut entry = Entry::new(account, role, "setting.changed").entity("setting", definition.key);
    if definition.owner == Owner::DepartmentHead
        && let Some(head_id) = heads::acting(account.id).await?.and_then(|head| head.acting_for_id)
    {
        entry = entry.acting_for(head_id);
    }

    entry.record().await
}

fn shown(definition: &Definition, saved: Option<&ClinicSetting>, names: &BTreeMap<i64, String>) -> Value {
    json!({
        "key": definition.key,
        "label": definition.label,
        "owner": definition.owner,
        "value": saved.map(|version| &version.value),
        "suggested": definition.preset,
        "version_no": saved.map(|version| version.version_no),
        "changed_by": saved.map(|version| json!({ "id": version.changed_by, "full_name": names.get(&version.changed_by) })),
        "changed_at": saved.map(|version| version.created_at),
        "reason": saved.and_then(|version| version.reason.as_deref()),
        "effect": definition.effect,
    })
}
