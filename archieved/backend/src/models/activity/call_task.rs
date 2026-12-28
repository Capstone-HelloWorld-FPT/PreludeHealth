use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Account, Patient, TherapySession, TreatmentEpisode, Visit};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum CallTaskKind {
    /// Ask whether to keep the day with another doctor or to move.
    ChooseDay,
    /// Find another time: the person in charge doesn't work then any more.
    Rebook,
    /// The week of a planned visit now has a shift, so a slot can be booked.
    BookPlanned,
    /// A slot opened for somebody on the waiting list.
    SlotFree,
    /// Tell the patient about a change they can't see in the application.
    TellChange,
    /// Ask why the patient keeps cancelling.
    AskWhyCancelled,
}

/// Somebody the reception has to phone. It holds no medical information.
#[model]
pub struct CallTask {
    pub id: Uuid,
    pub patient_id: Uuid,
    pub episode_id: Option<Uuid>,
    pub visit_id: Option<Uuid>,
    pub therapy_session_id: Option<Uuid>,
    pub kind: CallTaskKind,
    /// How the call went, written by whoever made it.
    pub result: Option<String>,
    #[default]
    pub created_at: Timestamp,
    pub done_at: Option<Timestamp>,
    pub done_by: Option<i64>,

    #[belongs_to]
    pub patient: BelongsTo<Patient>,
    #[belongs_to]
    pub episode: BelongsTo<Option<TreatmentEpisode>>,
    #[belongs_to]
    pub visit: BelongsTo<Option<Visit>>,
    #[belongs_to]
    pub therapy_session: BelongsTo<Option<TherapySession>>,
    #[belongs_to(foreign_key = "done_by")]
    pub finisher: BelongsTo<Option<Account>>,
}
