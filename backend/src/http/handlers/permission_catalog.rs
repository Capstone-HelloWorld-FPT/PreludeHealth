use laravel::prelude::*;

use crate::models::{Account, PermissionPolicy};
use crate::services::permissions::{self, Catalog};

pub async fn index(Authenticated(account): Authenticated<Account>) -> laravel::Result<Json<Catalog>> {
    account.authorize(PermissionPolicy::view_catalog, ()).await?;

    Ok(Json(permissions::catalog()))
}
