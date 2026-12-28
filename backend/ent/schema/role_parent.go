package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// RoleParent links a role to an inherited parent role with optional scope context and expiry.
type RoleParent struct {
	ent.Schema
}

func (RoleParent) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("role_id"),
		field.Int64("parent_role_id"),
		field.JSON("context", map[string]string{}).Default(map[string]string{}),
		field.Time("expires_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (RoleParent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("role", Role.Type).Ref("parent_links").Field("role_id").Unique().Required(),
		edge.From("parent", Role.Type).Ref("child_links").Field("parent_role_id").Unique().Required(),
	}
}

func (RoleParent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("role_id", "parent_role_id", "context").Unique(),
		index.Fields("parent_role_id"),
	}
}
