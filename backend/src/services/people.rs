//! People as the API names them: only enough to recognise them.

use std::collections::HashMap;

use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::civil::Date;
use serde::Serialize;

use crate::models::{Account, Patient};

#[derive(Clone, Debug, Serialize)]
pub struct AccountRef {
    pub id: i64,
    pub full_name: String,
}

impl From<&Account> for AccountRef {
    fn from(account: &Account) -> Self {
        Self {
            id: account.id,
            full_name: account.full_name(),
        }
    }
}

#[derive(Clone, Debug, Serialize)]
pub struct PatientRef {
    pub id: Uuid,
    pub full_name: String,
    pub date_of_birth: Option<Date>,
}

impl From<&Patient> for PatientRef {
    fn from(patient: &Patient) -> Self {
        Self {
            id: patient.id,
            full_name: patient.full_name(),
            date_of_birth: patient.date_of_birth,
        }
    }
}

/// The names a list needs, loaded in two queries.
pub struct People {
    accounts: HashMap<i64, AccountRef>,
    patients: HashMap<Uuid, PatientRef>,
}

impl People {
    pub async fn load(
        account_ids: impl IntoIterator<Item = i64>,
        patient_ids: impl IntoIterator<Item = Uuid>,
    ) -> laravel::Result<Self> {
        let accounts = Account::find_many(account_ids.into_iter().collect::<Vec<_>>()).await?;
        let patients = Patient::find_many(patient_ids.into_iter().collect::<Vec<_>>()).await?;

        Ok(Self {
            accounts: accounts.iter().map(|it| (it.id, it.into())).collect(),
            patients: patients.iter().map(|it| (it.id, it.into())).collect(),
        })
    }

    pub fn account(&self, id: i64) -> laravel::Result<AccountRef> {
        self.accounts.get(&id).cloned().or_abort(404)
    }

    pub fn optional_account(&self, id: Option<i64>) -> laravel::Result<Option<AccountRef>> {
        id.map(|id| self.account(id)).transpose()
    }

    pub fn patient(&self, id: Uuid) -> laravel::Result<PatientRef> {
        self.patients.get(&id).cloned().or_abort(404)
    }
}
