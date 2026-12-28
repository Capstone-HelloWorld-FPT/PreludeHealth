//! The signed-in routes of `port/contract/clinic_sessions.json`.

use laravel::prelude::*;

use crate::http::handlers::therapy_session_bookings;

pub fn routes(route: &mut Router) {
    route.patch("/therapy-sessions/{session}", therapy_session_bookings::update);
    route.put(
        "/therapy-sessions/{session}/cancellation",
        therapy_session_bookings::cancel,
    );
}
