//! What one flow needs from another flow, as traits, so each flow can be built and tested before the other exists.
//!
//! Every file here is one port: a trait, the plain data it exchanges, and a fake that stands in until the owning ticket
//! connects the real thing. `README.md` explains how to use and connect one; `contract/` and `mock/` are for the clients.

use std::sync::{Mutex, PoisonError};

use laravel::config::app::Environment;

pub mod alerts;
pub mod bookings;
pub mod care;
pub mod caregivers;
pub mod consents;
pub mod deadlines;
pub mod decision_makers;
pub mod examinations;
pub mod exercise_fit;
pub mod files;
pub mod heads;
pub mod notices;
pub mod roadmaps;
pub mod settings;
pub mod shifts;
pub mod suggestions;
pub mod treatment_consents;

#[derive(Debug, thiserror::Error)]
#[error("{0} isn't connected yet: only its fake exists, and fakes never run outside local and testing")]
pub struct NotConnected(&'static str);

/// Builds a fake, or fails where real people use the application.
fn fake<T: Default>(port: &'static str) -> laravel::Result<T> {
    match laravel::config().app.env {
        Environment::Local | Environment::Testing => Ok(T::default()),
        _ => Err(NotConnected(port).into()),
    }
}

/// A value a fake returns, which a test may replace.
#[derive(Debug, Default)]
pub struct Canned<T>(Mutex<T>);

impl<T: Clone> Canned<T> {
    pub fn new(value: T) -> Self {
        Self(Mutex::new(value))
    }

    pub fn set(&self, value: T) {
        *self.0.lock().unwrap_or_else(PoisonError::into_inner) = value;
    }

    pub fn get(&self) -> T {
        self.0.lock().unwrap_or_else(PoisonError::into_inner).clone()
    }
}

impl<T: Clone> Canned<Vec<T>> {
    /// Remembers one call, for a test to check later. A rollback doesn't undo it.
    pub fn record(&self, value: T) {
        self.0.lock().unwrap_or_else(PoisonError::into_inner).push(value);
    }
}
