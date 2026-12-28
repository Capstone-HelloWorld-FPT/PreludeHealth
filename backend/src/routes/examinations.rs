//! The signed-in routes of `port/contract/examinations.json`.

use laravel::prelude::*;

use crate::http::handlers::clinical_stages;

pub fn routes(route: &mut Router) {
    route.put("/examinations/{examination}/clinical-stage", clinical_stages::update);
}
