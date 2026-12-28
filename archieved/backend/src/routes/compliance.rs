//! The signed-in routes of `port/contract/compliance.json`.

use laravel::prelude::*;

use crate::http::handlers::data_breaches;

pub fn routes(route: &mut Router) {
    route.get("/data-breaches", data_breaches::index);
    route.post("/data-breaches", data_breaches::store);
    route.patch("/data-breaches/{breach}", data_breaches::update);
}
