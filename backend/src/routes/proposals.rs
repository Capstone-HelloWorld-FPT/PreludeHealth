//! The signed-in routes of `port/contract/proposals.json`.

use laravel::prelude::*;

use crate::http::handlers::proposals;

pub fn routes(route: &mut Router) {
    route.get("/proposals", proposals::index);
    route.post("/episodes/{episode}/proposals", proposals::store);
    route.put("/proposals/{proposal}/decision", proposals::decide);
}
