package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PermissionNode grants or denies a permission pattern on a role or directly on an account.
type PermissionNode struct {
	ent.Schema
}

func (PermissionNode) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Enum("subject_type").Values("account", "role"),
		field.Int64("subject_id"),
		field.String("node").NotEmpty().MaxLen(128),
		field.Bool("allowed").Default(true),
		field.JSON("context", map[string]string{}).Default(map[string]string{}),
		field.Time("expires_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (PermissionNode) Indexes() []ent.Index {
	return []ent.Index{
		// Its prefix also serves lookups by subject.
		index.Fields("subject_type", "subject_id", "node", "context").Unique(),
	}
}
