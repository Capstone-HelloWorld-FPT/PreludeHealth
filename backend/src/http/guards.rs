use laravel::auth::RequestGuard;
use laravel::container::singleton;
use laravel::prelude::*;

use crate::models::Account;
use crate::services::jwt::{self, ACCESS_TOKEN_COOKIE};
use crate::services::permissions;

#[singleton]
pub struct JwtGuard;

impl RequestGuard for JwtGuard {
    type User = Account;

    async fn user(&self, request: &Request) -> laravel::Result<Option<Account>> {
        let token = request
            .cookie(ACCESS_TOKEN_COOKIE)
            .or_else(|| request.bearer_token().map(str::to_owned));

        let Some(token) = token else {
            return Ok(None);
        };

        let Some((account_id, area)) = jwt::verify_access_token(&token) else {
            return Ok(None);
        };

        permissions::enter_area(area);

        Ok(Account::find(account_id)
            .await?
            .filter(|account| !account.is_suspended()))
    }
}
