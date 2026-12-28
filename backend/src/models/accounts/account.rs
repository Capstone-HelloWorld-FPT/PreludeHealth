use laravel::auth::social::Provider;
use laravel::auth::{Access, Authenticatable, RememberToken, policy};
use laravel::db;
use laravel::hash::PasswordHash;
use laravel::mail::Address;
use laravel::model::{Faker, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::time::civil::Date;
use serde::{Deserialize, Serialize};

use crate::config::permissions::Permissions;
use crate::port::settings::Settings;
use crate::services::permissions::{self, Permission, PermissionContext};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum BiologicalSex {
    Male,
    Female,
    Intersex,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum AccountStatus {
    Active,
    Suspended,
}

#[model]
#[derive(Authenticatable)]
pub struct Account {
    pub id: i64,
    pub first_name: String,
    pub middle_name: Option<String>,
    pub last_name: String,
    pub biological_sex: Option<BiologicalSex>,
    pub date_of_birth: Option<Date>,
    pub email: Option<String>,
    pub phone: Option<String>,
    pub email_verified_at: Option<Timestamp>,
    #[serde(skip)]
    pub password: Option<PasswordHash>,
    #[serde(skip)]
    pub remember_token: Option<RememberToken>,
    pub provider: Option<Provider>,
    pub provider_id: Option<String>,
    #[serde(skip)]
    pub avatar_path: Option<String>,
    #[default]
    pub status: AccountStatus,
    pub phone_verified_at: Option<Timestamp>,
    /// Wrong passwords since the last sign-in or lock.
    #[default]
    pub failed_login_count: i16,
    pub locked_until: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl Account {
    pub fn full_name(&self) -> String {
        match self.middle_name.as_deref() {
            Some(middle) if !middle.is_empty() => {
                format!("{} {} {}", self.first_name, middle, self.last_name)
            }
            _ => format!("{} {}", self.first_name, self.last_name),
        }
    }

    /// Where to email the account, if it has an email address.
    pub fn mail_address(&self) -> Option<Address> {
        let email = self.email.as_deref()?;

        Some(Address::new(email).with_name(self.full_name()))
    }

    /// The avatar's API URL, versioned by its stored filename so a new upload busts browser caches.
    pub fn avatar_url(&self) -> Option<String> {
        let path = self.avatar_path.as_deref()?;
        let version = path.rsplit('/').next()?.split('.').next()?;

        Some(format!("/api/profile/avatar?v={version}"))
    }

    pub fn has_completed_profile(&self) -> bool {
        self.biological_sex.is_some() && self.date_of_birth.is_some()
    }

    /// Super admins come from `SUPER_ADMINS`, not the database, and only count once the email is
    /// verified, so nobody can claim one by registering its address first.
    pub fn is_super_admin(&self) -> bool {
        let Some(email) = self.email.as_deref() else {
            return false;
        };

        self.email_verified_at.is_some() && laravel::config().section::<Permissions>().lists(email)
    }

    pub fn is_suspended(&self) -> bool {
        self.status == AccountStatus::Suspended
    }

    /// Whether signing in with a password is blocked for now. Sessions already open keep working.
    pub fn is_locked(&self) -> bool {
        self.locked_until
            .is_some_and(|until| until > laravel::now().timestamp())
    }

    /// Counts a wrong password and locks the account at the limit, in one statement so that
    /// parallel guesses all count.
    pub async fn record_failed_login(&self) -> laravel::Result<()> {
        let settings = laravel::resolve::<dyn Settings>().await?;
        let limit = settings.number("login_failures_max").await?;
        let minutes = settings.number("login_lock_minutes").await?;
        let locked_until = laravel::now().plus(minutes.minutes()).timestamp();

        db::query!(
            "UPDATE accounts SET \
             locked_until = CASE WHEN failed_login_count + 1 >= {limit} THEN {locked_until} ELSE locked_until END, \
             failed_login_count = CASE WHEN failed_login_count + 1 >= {limit} THEN 0 ELSE failed_login_count + 1 END \
             WHERE id = {self.id}"
        )
        .update()
        .await?;

        Ok(())
    }

    pub async fn has_permission(&self, permission: Permission, ctx: &PermissionContext) -> laravel::Result<bool> {
        permissions::check(self, permission, ctx).await
    }
}

pub struct AccountPolicy;

#[policy]
impl AccountPolicy {
    pub async fn view_any(account: &Account) -> laravel::Result<Access> {
        permissions::require_any(
            account,
            &[Permission::AccountsView],
            "You do not have permission to view accounts.",
        )
        .await
    }
}

#[factory(Account)]
pub struct AccountFactory;

impl AccountFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Account> {
        create!(Account {
            first_name: fake.first_name(),
            last_name: fake.last_name(),
            biological_sex: BiologicalSex::Female,
            date_of_birth: Date::constant(1995, 6, 15),
            email: fake.unique().email(),
            email_verified_at: laravel::now(),
            password: "password",
        })
    }

    #[must_use]
    pub fn unverified(self) -> Self {
        self.state(|account, _| account.email_verified_at(None::<Timestamp>))
    }

    #[must_use]
    pub fn incomplete_profile(self) -> Self {
        self.state(|account, _| {
            account
                .biological_sex(None::<BiologicalSex>)
                .date_of_birth(None::<Date>)
        })
    }
}
