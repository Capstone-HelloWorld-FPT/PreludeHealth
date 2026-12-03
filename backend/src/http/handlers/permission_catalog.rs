use laravel::prelude::*;

use crate::models::{PermissionPolicy, User};
use crate::services::permissions::{self, Catalog};

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Json<Catalog>> {
    user.authorize(PermissionPolicy::view_catalog, ()).await?;

    Ok(Json(permissions::catalog()))
}
