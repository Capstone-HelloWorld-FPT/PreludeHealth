// Release builds open no console window next to the app.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod account;
mod app;
mod drafts;
mod job;
mod models;
mod qa;
mod theme;
mod ui;
mod worker;

fn main() {
    app::run();
}
