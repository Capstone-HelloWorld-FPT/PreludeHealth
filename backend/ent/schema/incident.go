package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// IncidentReport is kept apart from the patient's record on purpose: it links to no patient.
type IncidentReport struct {
	ent.Schema
}

func (IncidentReport) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Time("occurred_at"),
		field.String("place").MaxLen(200),
		field.Text("description"),
		field.Enum("assessment").Values("mild", "moderate", "severe"),
		field.Enum("level").Values("NC0", "NC1", "NC2", "NC3"),
		field.String("affected_person").Optional().Nillable().MaxLen(200),
		field.Text("affected_condition"),
		field.Text("first_aid"),
		field.Bool("is_patient_told"),
		field.Bool("is_family_told"),
		field.Text("witnesses").Optional().Nillable(),
		field.Int64("reported_by"),
		field.String("incident_group").Optional().Nillable().MaxLen(200),
		field.String("cause_group").Optional().Nillable().MaxLen(200),
		field.Text("prevention").Optional().Nillable(),
		field.Time("prevention_due_on").SchemaType(dateColumn),
		field.Time("prevention_recorded_at").Optional().Nillable(),
		field.Int64("prevention_recorded_by").Optional().Nillable(),
		field.Int("prevention_reminders_sent").Default(0),
		createdAt(),
	}
}

func (IncidentReport) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"incident_reports_prevention_rule": `(prevention IS NULL) = (prevention_recorded_at IS NULL)`,
	})
}

func (IncidentReport) Edges() []ent.Edge {
	return []ent.Edge{
		link("reporter", Account.Type, "reported_by"),
		optionalLink("prevention_recorder", Account.Type, "prevention_recorded_by"),
	}
}

func (IncidentReport) Indexes() []ent.Index {
	return []ent.Index{index.Fields("reported_by"), index.Fields("prevention_due_on")}
}
