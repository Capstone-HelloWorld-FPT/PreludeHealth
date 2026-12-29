package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// The first five are what people may choose. Rescheduled: moved, and the new booking names this one. Treatment
// stopped: the episode or the order behind it ended.
func cancelReason() ent.Field {
	return field.Enum("cancel_reason").
		Values("busy", "health", "transport", "clinic_problem", "other", "rescheduled", "treatment_stopped").
		Optional().Nillable()
}

// Visit is a patient seeing a doctor. Moving one keeps its ID, and copies the old time to a cancelled row that it
// names in replaces_visit_id.
type Visit struct {
	ent.Schema
}

func (Visit) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.UUID("episode_id", uuidType).Optional().Nillable(),
		field.Int64("doctor_id"),
		field.Int64("covering_doctor_id").Optional().Nillable(),
		field.Enum("kind").Values("first", "follow_up", "review"),
		// Planned: only the week is known, no slot yet.
		field.Enum("status").Values("planned", "booked", "checked_in", "completed", "missed", "cancelled"),
		field.UUID("shift_id", uuidType).Optional().Nillable(),
		field.Time("starts_at").Optional().Nillable(),
		field.Time("ends_at").Optional().Nillable(),
		// A Monday.
		field.Time("planned_week").SchemaType(dateColumn).Optional().Nillable(),
		// The day or week the main doctor chose. Moving the visit stays within tolerance_days of it.
		field.Time("due_from").SchemaType(dateColumn).Optional().Nillable(),
		field.Time("due_until").SchemaType(dateColumn).Optional().Nillable(),
		field.Int("tolerance_days").Optional().Nillable(),
		// What the patient wants when another doctor would see them. Without an answer the day is kept.
		field.Enum("patient_choice").Values("waiting", "keep_day", "reschedule").Optional().Nillable(),
		field.Time("checked_in_at").Optional().Nillable(),
		cancelReason(),
		field.Text("cancel_note").Optional().Nillable(),
		field.Int64("cancelled_by").Optional().Nillable(),
		field.Time("cancelled_at").Optional().Nillable(),
		field.Time("plan_alerted_at").Optional().Nillable(),
		field.UUID("replaces_visit_id", uuidType).Optional().Nillable(),
		field.Int64("created_by"),
	}
}

func (Visit) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"visits_time_rule": `(starts_at IS NULL) = (ends_at IS NULL) AND (starts_at IS NOT NULL OR status IN ('planned', 'cancelled'))`,
	})
}

func (Visit) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		optionalLink("episode", TreatmentEpisode.Type, "episode_id"),
		link("doctor", Account.Type, "doctor_id"),
		optionalLink("covering_doctor", Account.Type, "covering_doctor_id"),
		optionalLink("canceller", Account.Type, "cancelled_by"),
		link("creator", Account.Type, "created_by"),
		optionalLink("shift", Shift.Type, "shift_id"),
		edge.To("replaced_by", Visit.Type).Unique().Annotations(entsql.OnDelete(entsql.NoAction)).
			From("replaces").Field("replaces_visit_id").Unique(),
	}
}

func (Visit) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("patient_id"), index.Fields("episode_id"), index.Fields("starts_at"), index.Fields("shift_id"),
	}
}

// TherapySession is a session at the clinic. It moves the way a Visit does.
type TherapySession struct {
	ent.Schema
}

func (TherapySession) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.UUID("order_id", uuidType),
		field.Int64("therapist_id"),
		field.Int64("covering_therapist_id").Optional().Nillable(),
		field.Enum("status").Values("booked", "checked_in", "recorded", "not_done", "missed", "cancelled").Default("booked"),
		field.Bool("is_assessment_only").Default(false),
		field.UUID("shift_id", uuidType),
		field.Time("starts_at"),
		field.Time("ends_at"),
		cancelReason(),
		field.Text("cancel_note").Optional().Nillable(),
		field.Int64("cancelled_by").Optional().Nillable(),
		field.Time("cancelled_at").Optional().Nillable(),
		field.UUID("replaces_session_id", uuidType).Optional().Nillable(),
		// Measured before the exercises.
		field.Int("systolic").Optional().Nillable(),
		field.Int("diastolic").Optional().Nillable(),
		field.Int("pulse").Optional().Nillable(),
		field.Text("note").Optional().Nillable(),
		field.Int64("recorded_by").Optional().Nillable(),
		field.Time("recorded_at").Optional().Nillable(),
		field.Int64("created_by"),
	}
}

func (TherapySession) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("order", TherapyOrder.Type, "order_id"),
		link("therapist", Account.Type, "therapist_id"),
		optionalLink("covering_therapist", Account.Type, "covering_therapist_id"),
		optionalLink("canceller", Account.Type, "cancelled_by"),
		link("creator", Account.Type, "created_by"),
		link("shift", Shift.Type, "shift_id"),
		optionalLink("recorder", Account.Type, "recorded_by"),
		edge.To("replaced_by", TherapySession.Type).Unique().Annotations(entsql.OnDelete(entsql.NoAction)).
			From("replaces").Field("replaces_session_id").Unique(),
	}
}

func (TherapySession) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id", "starts_at"), index.Fields("shift_id")}
}

// SlotWaitlistEntry is a patient waiting for a free slot between two days.
type SlotWaitlistEntry struct {
	ent.Schema
}

func (SlotWaitlistEntry) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.Enum("kind").Values("visit", "therapy_session"),
		field.Time("wanted_from").SchemaType(dateColumn),
		field.Time("wanted_until").SchemaType(dateColumn),
		field.Int64("created_by"),
		field.Time("ended_at").Optional().Nillable(),
		createdAt(),
	}
}

func (SlotWaitlistEntry) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		link("creator", Account.Type, "created_by"),
	}
}

func (SlotWaitlistEntry) Indexes() []ent.Index {
	return []ent.Index{index.Fields("wanted_until")}
}

// CallTask is somebody the reception has to phone. It holds no medical information.
type CallTask struct {
	ent.Schema
}

func (CallTask) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		// What the call is about: at most one of them.
		field.UUID("episode_id", uuidType).Optional().Nillable(),
		field.UUID("visit_id", uuidType).Optional().Nillable(),
		field.UUID("therapy_session_id", uuidType).Optional().Nillable(),
		// choose_day: keep the day with another doctor, or move. rebook: the person in charge doesn't work then any more.
		// book_planned: a planned week now has a shift. slot_free: for somebody on the waiting list. tell_change: a change
		// they can't see in the application. ask_why_cancelled: they keep cancelling. sign_again: the patient decides for
		// themselves now. find_representative: somebody has to decide for them.
		field.Enum("kind").Values(
			"choose_day", "rebook", "book_planned", "slot_free", "tell_change", "ask_why_cancelled", "stop_exercising",
			"sign_again", "find_representative",
		),
		field.Text("result").Optional().Nillable(),
		// Nothing, when the system closed it. Nobody was reached by no_answer and wrong_number.
		field.Enum("outcome").Values("reached", "no_answer", "wrong_number", "wants_to_stop", "in_hospital").Optional().Nillable(),
		field.Time("done_at").Optional().Nillable(),
		// Nobody, when the system closed it.
		field.Int64("done_by").Optional().Nillable(),
		createdAt(),
	}
}

func (CallTask) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		optionalLink("episode", TreatmentEpisode.Type, "episode_id"),
		optionalLink("visit", Visit.Type, "visit_id"),
		optionalLink("therapy_session", TherapySession.Type, "therapy_session_id"),
		optionalLink("finisher", Account.Type, "done_by"),
	}
}

func (CallTask) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("created_at"),
		index.Fields("patient_id", "kind").Unique().StorageKey("call_tasks_one_open_per_patient").
			Annotations(entsql.IndexWhere("((done_at IS NULL) AND (episode_id IS NULL) AND (visit_id IS NULL) AND (therapy_session_id IS NULL))")),
		index.Fields("episode_id", "kind").Unique().StorageKey("call_tasks_one_open_per_episode").
			Annotations(entsql.IndexWhere("((done_at IS NULL) AND (episode_id IS NOT NULL))")),
		index.Fields("visit_id", "kind").Unique().StorageKey("call_tasks_one_open_per_visit").
			Annotations(entsql.IndexWhere("((done_at IS NULL) AND (visit_id IS NOT NULL))")),
		index.Fields("therapy_session_id", "kind").Unique().StorageKey("call_tasks_one_open_per_session").
			Annotations(entsql.IndexWhere("((done_at IS NULL) AND (therapy_session_id IS NOT NULL))")),
	}
}
