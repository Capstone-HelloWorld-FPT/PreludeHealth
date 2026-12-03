use laravel::auth::RequestGuard;
use laravel::container::singleton;
use laravel::prelude::*;

use crate::models::User;
use crate::services::jwt::{self, ACCESS_TOKEN_COOKIE};

#[singleton]
pub struct JwtGuard;

impl RequestGuard for JwtGuard {
    type User = User;

    async fn user(&self, request: &Request) -> laravel::Result<Option<User>> {
        let token = request
            .cookie(ACCESS_TOKEN_COOKIE)
            .or_else(|| request.bearer_token().map(str::to_owned));

        let Some(token) = token else {
            return Ok(None);
        };

        let Some(user_id) = jwt::verify_access_token(&token) else {
            return Ok(None);
        };

        User::find(user_id).await
    }
}
