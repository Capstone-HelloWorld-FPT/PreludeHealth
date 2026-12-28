//! The signed-in routes of `port/contract/schedule.json`.

use laravel::prelude::*;

use crate::http::handlers::{call_tasks, covering_doctors, my_appointments, slot_waitlist, visits};

pub fn routes(route: &mut Router) {
    route.get("/visits", visits::index);
    route.post("/visits", visits::store);
    route.get("/visits/{visit}", visits::show);
    route.patch("/visits/{visit}", visits::update);
    route.put("/visits/{visit}/check-in", visits::check_in);
    route.put("/visits/{visit}/cancellation", visits::cancel);
    route.put("/visits/{visit}/covering-doctor", covering_doctors::update);
    route.put("/visits/{visit}/patient-choice", covering_doctors::choose);
    route.get("/me/appointments", my_appointments::index);
    route.get("/slot-waitlist", slot_waitlist::index);
    route.post("/slot-waitlist", slot_waitlist::store);
    route.delete("/slot-waitlist/{entry}", slot_waitlist::destroy);
    route.get("/call-tasks", call_tasks::index);
    route.put("/call-tasks/{task}/result", call_tasks::update);
}
