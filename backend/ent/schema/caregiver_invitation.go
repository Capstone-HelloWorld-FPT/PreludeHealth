package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// CaregiverInvitation lets one relative of a patient sign up. It opens nothing of the patient's record by itself.
type CaregiverInvitation struct {
	ent.Schema
}

func (CaregiverInvitation) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.String("code_hash").NotEmpty().Unique().Immutable().Sensitive(),
		field.Int64("invited_by"),
		createdAt(),
		field.Time("expires_at"),
		field.Int64("used_by").Optional().Nillable(),
		field.Time("used_at").Optional().Nillable(),
	}
}

func (CaregiverInvitation) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		link("inviter", Account.Type, "invited_by"),
		optionalLink("caregiver", Account.Type, "used_by"),
	}
}

func (CaregiverInvitation) Indexes() []ent.Index {
	return []ent.Index{index.Fields("patient_id")}
}
