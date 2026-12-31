package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// CaregiverLink is what a patient opens to a relative. An invitation becomes a link once somebody uses its code, and the
// link opens nothing until whoever controls the record approves it.
type CaregiverLink struct {
	ent.Schema
}

func (CaregiverLink) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.Int64("caregiver_id").Optional().Nillable(),
		// Only the hash is kept.
		field.String("code_hash").MaxLen(64).Unique(),
		field.Time("code_expires_at"),
		field.Enum("status").Values("invited", "pending", "active", "ended").Default("invited"),
		field.Enum("end_reason").Values("rejected", "revoked", "left", "deceased").Optional().Nillable(),
		field.JSON("groups", []string{}),
		// The last day it opens anything. Nothing means until somebody ends it.
		field.Time("ends_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Int64("created_by"),
		field.Int64("decided_by").Optional().Nillable(),
		field.Time("decided_at").Optional().Nillable(),
		field.Time("ended_at").Optional().Nillable(),
		createdAt(),
	}
}

func (CaregiverLink) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		optionalLink("caregiver", Account.Type, "caregiver_id"),
		link("creator", Account.Type, "created_by"),
		optionalLink("decider", Account.Type, "decided_by"),
	}
}

func (CaregiverLink) Indexes() []ent.Index {
	return []ent.Index{index.Fields("patient_id"), index.Fields("caregiver_id")}
}
