package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// DeathReport is news that a patient died, kept even when it turns out to be wrong.
type DeathReport struct {
	ent.Schema
}

func (DeathReport) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		// Who brought the news.
		field.String("informant").MaxLen(200),
		field.Time("informed_at"),
		field.Time("died_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Int64("reported_by"),
		field.Time("mistaken_at").Optional().Nillable(),
		field.Int64("mistaken_by").Optional().Nillable(),
		createdAt(),
	}
}

func (DeathReport) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		link("reporter", Account.Type, "reported_by"),
		optionalLink("corrector", Account.Type, "mistaken_by"),
	}
}

func (DeathReport) Indexes() []ent.Index {
	return []ent.Index{index.Fields("patient_id")}
}
