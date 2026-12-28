package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AccountRole assigns a role to an account with optional scope context and expiry.
type AccountRole struct {
	ent.Schema
}

func (AccountRole) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("account_id"),
		field.Int64("role_id"),
		field.JSON("context", map[string]string{}).Default(map[string]string{}),
		field.Time("expires_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (AccountRole) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("account", Account.Type).Ref("account_roles").Field("account_id").Unique().Required(),
		edge.From("role", Role.Type).Ref("account_roles").Field("role_id").Unique().Required(),
	}
}

func (AccountRole) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("account_id", "role_id", "context").Unique(),
		index.Fields("role_id"),
	}
}
