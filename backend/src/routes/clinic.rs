//! The signed-in routes of `port/contract/clinic.json`.

use laravel::prelude::*;

use crate::http::handlers::{department_head, head_delegations, settings};

pub fn routes(route: &mut Router) {
    route.put("/department-head", department_head::update);

    route.get("/head-delegations", head_delegations::index);
    route.post("/head-delegations", head_delegations::store);
    route.delete("/head-delegations/{delegation}", head_delegations::destroy);

    route.get("/settings", settings::index);
    route.put("/settings/{key}", settings::update);
}
