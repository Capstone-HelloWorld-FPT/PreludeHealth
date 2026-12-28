//! The signed-in routes of `port/contract/therapy_orders.json`.

use laravel::prelude::*;

use crate::http::handlers::{therapist_assignments, therapy_orders};

pub fn routes(route: &mut Router) {
    route.get("/therapy-orders", therapy_orders::index);
    route.post("/episodes/{episode}/therapy-orders", therapy_orders::store);
    route.delete("/therapy-orders/{order}", therapy_orders::destroy);
    route.get(
        "/therapy-orders/{order}/therapist-candidates",
        therapist_assignments::candidates,
    );
    route.put("/therapy-orders/{order}/therapist", therapist_assignments::update);
    route.get("/therapy-orders/{order}/handover", therapist_assignments::show_handover);
    route.put(
        "/therapy-orders/{order}/handover",
        therapist_assignments::update_handover,
    );
    route.post(
        "/therapy-orders/{order}/therapist-changes",
        therapist_assignments::change,
    );
}
