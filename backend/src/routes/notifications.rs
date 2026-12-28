//! The signed-in routes of `port/contract/notifications.json`.

use laravel::prelude::*;

use crate::http::handlers::notifications;

pub fn routes(route: &mut Router) {
    route.get("/me/notifications", notifications::index);
    route.put("/me/notifications/{notification}/read", notifications::read);
}
