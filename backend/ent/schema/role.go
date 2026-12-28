package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

type Role struct {
	ent.Schema
}

func (Role) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.String("name").NotEmpty().Unique().MaxLen(64),
		field.String("label").NotEmpty().MaxLen(128),
		field.String("description").Optional().Nillable().MaxLen(512),
		field.Int32("weight").Default(0),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Role) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("account_roles", AccountRole.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("parent_links", RoleParent.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("child_links", RoleParent.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}
