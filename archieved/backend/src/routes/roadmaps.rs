//! The signed-in routes of `port/contract/roadmaps.json`.

use laravel::prelude::*;

use crate::http::handlers::{
    roadmap_decisions, roadmap_pauses, roadmap_reviews, roadmap_versions, roadmaps, treatment_consents,
};

pub fn routes(route: &mut Router) {
    route.get("/episodes/{episode}/roadmap", roadmaps::show);
    route.get("/episodes/{episode}/roadmap-versions", roadmap_versions::index);
    route.get("/roadmap-versions/{version}", roadmap_versions::show);
    route.put("/roadmap-versions/{version}/decision", roadmap_decisions::update);
    route.put("/roadmap-versions/{version}/pause", roadmap_pauses::update);
    route.delete("/roadmap-versions/{version}/pause", roadmap_pauses::destroy);
    route.put("/roadmap-versions/{version}/review", roadmap_reviews::update);
    route.post(
        "/roadmap-versions/{version}/treatment-consents",
        treatment_consents::store,
    );
}
