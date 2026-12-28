//! The signed-in routes of `port/contract/main_doctors.json`.

use laravel::prelude::*;

use crate::http::handlers::doctor_changes;

pub fn routes(route: &mut Router) {
    route.get("/assignment-requests", doctor_changes::index);
    route.get("/assignment-requests/{request}", doctor_changes::show);
    route.put(
        "/assignment-requests/{request}/handover",
        doctor_changes::update_handover,
    );
    route.put("/assignment-requests/{request}/decision", doctor_changes::decide);
    route.post("/episodes/{episode}/doctor-change-requests", doctor_changes::store);
}
