package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// HeadDelegation lends one role of an absent department head to another doctor for a while. platform/rbac reads it on
// every check, so it starts, ends and is revoked by itself.
type HeadDelegation struct {
	ent.Schema
}

func (HeadDelegation) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("from_account_id"),
		field.Int64("to_account_id"),
		field.Int64("role_id"),
		// The first moment of the first day, and of the day after the last one.
		field.Time("starts_at"),
		field.Time("ends_at"),
		field.UUID("document_file_id", uuidType),
		// The authority's approval, which a long absence needs.
		field.UUID("approval_file_id", uuidType).Optional().Nillable(),
		field.Int64("created_by"),
		createdAt(),
		field.Time("revoked_at").Optional().Nillable(),
		// The longest absence, in days, that people were reminded about.
		field.Int("reminded_days").NonNegative().Default(0),
		field.Bool("is_end_logged").Default(false),
	}
}

func (HeadDelegation) Edges() []ent.Edge {
	return []ent.Edge{
		link("from_account", Account.Type, "from_account_id"),
		link("to_account", Account.Type, "to_account_id"),
		link("role", Role.Type, "role_id"),
		link("document_file", Upload.Type, "document_file_id"),
		optionalLink("approval_file", Upload.Type, "approval_file_id"),
		link("creator", Account.Type, "created_by"),
	}
}

func (HeadDelegation) Indexes() []ent.Index {
	return []ent.Index{index.Fields("to_account_id"), index.Fields("from_account_id", "role_id")}
}

func (HeadDelegation) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"head_delegations_time_rule":   `ends_at > starts_at`,
		"head_delegations_people_rule": `from_account_id <> to_account_id`,
	})
}
