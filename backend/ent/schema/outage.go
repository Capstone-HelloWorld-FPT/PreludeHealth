package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Outage is a time the clinic worked on paper, or the system was down.
type Outage struct {
	ent.Schema
}

func (Outage) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Enum("kind").Values("server", "clinic_network", "power"),
		field.Time("started_at"),
		// Nil while it lasts.
		field.Time("ended_at").Optional().Nillable(),
		field.Text("note").Optional().Nillable(),
		field.Int64("recorded_by"),
		// Set once every paper sheet was entered.
		field.Int("paper_sheets").Optional().Nillable(),
		field.Time("closed_at").Optional().Nillable(),
		createdAt(),
	}
}

func (Outage) Edges() []ent.Edge {
	return []ent.Edge{link("recorder", Account.Type, "recorded_by")}
}

// BackfillEntry is one paper sheet typed in afterwards. createdAt is when it was entered.
type BackfillEntry struct {
	ent.Schema
}

func (BackfillEntry) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("outage_id", uuidType),
		field.UUID("patient_id", uuidType),
		field.Int("sheet_number").Positive(),
		field.Enum("kind").Values("emergency", "exercise_lock", "hospital", "consent", "caregiver", "intake",
			"examination", "assessment", "attendance", "session", "appointment", "call"),
		field.Time("occurred_at"),
		field.Text("content"),
		field.UUID("therapy_session_id", uuidType).Optional().Nillable(),
		field.UUID("roadmap_item_id", uuidType).Optional().Nillable(),
		// The record already held something newer: both are kept until the main doctor chooses.
		field.Bool("is_conflict").Default(false),
		field.Enum("kept").Values("paper", "system", "both").Optional().Nillable(),
		field.Int64("chosen_by").Optional().Nillable(),
		field.Int64("entered_by"),
		createdAt(),
	}
}

func (BackfillEntry) Edges() []ent.Edge {
	return []ent.Edge{
		link("outage", Outage.Type, "outage_id"),
		link("patient", Patient.Type, "patient_id"),
		optionalLink("therapy_session", TherapySession.Type, "therapy_session_id"),
		optionalLink("roadmap_item", RoadmapItem.Type, "roadmap_item_id"),
		link("enterer", Account.Type, "entered_by"),
	}
}

func (BackfillEntry) Indexes() []ent.Index {
	return []ent.Index{index.Fields("outage_id", "sheet_number").Unique()}
}
