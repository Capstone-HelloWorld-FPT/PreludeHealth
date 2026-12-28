//! The names the API uses for a therapist's skills. The database keeps the short codes.

use laravel::prelude::*;
use serde::{Deserialize, Serialize};

use crate::models::TherapyType;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Skill {
    Physical,
    Occupational,
    Speech,
}

impl From<TherapyType> for Skill {
    fn from(skill: TherapyType) -> Self {
        match skill {
            TherapyType::Physical => Self::Physical,
            TherapyType::Occupational => Self::Occupational,
            TherapyType::Speech => Self::Speech,
        }
    }
}

impl From<Skill> for TherapyType {
    fn from(skill: Skill) -> Self {
        match skill {
            Skill::Physical => Self::Physical,
            Skill::Occupational => Self::Occupational,
            Skill::Speech => Self::Speech,
        }
    }
}
