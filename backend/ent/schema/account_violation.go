package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AccountViolation is one time a patient, representative or relative broke the terms of use, and what came of it.
type AccountViolation struct {
	ent.Schema
}

func (AccountViolation) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id"),
		field.Enum("category").Values("terms", "unshared_data", "others_account"),
		field.Enum("outcome").Values("warned", "locked"),
		field.Text("reason"),
		field.Text("evidence"),
		field.Int64("recorded_by"),
		createdAt(),
		// When the email about the lock was sent. A warning is a notice in the application instead.
		field.Time("emailed_at").Optional().Nillable(),
		field.Enum("unlock_ground").Values("complaint_upheld", "promised").Optional().Nillable(),
		field.Text("unlock_note").Optional().Nillable(),
		field.Int64("unlocked_by").Optional().Nillable(),
		field.Time("unlocked_at").Optional().Nillable(),
	}
}

func (AccountViolation) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"account_violations_unlock_rule": `((unlocked_at IS NULL) = (unlock_ground IS NULL)) AND ((unlocked_at IS NULL) = (unlock_note IS NULL)) AND ((unlocked_at IS NULL) = (unlocked_by IS NULL)) AND ((unlocked_at IS NULL) OR (outcome = 'locked'))`,
	})
}

func (AccountViolation) Edges() []ent.Edge {
	return []ent.Edge{
		link("account", Account.Type, "account_id"),
		link("recorder", Account.Type, "recorded_by"),
		optionalLink("unlocker", Account.Type, "unlocked_by"),
	}
}

func (AccountViolation) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id")}
}
