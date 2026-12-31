package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type RefreshToken struct {
	ent.Schema
}

func (RefreshToken) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("account_id"),
		field.String("token_hash").NotEmpty().Unique().Sensitive(),
		field.String("previous_token_hash").Optional().Nillable().Unique().Sensitive().
			Comment("Still accepted for a moment after a swap, in case the reply with the new token was lost"),
		field.Time("expires_at"),
		field.Time("last_active_at").Optional().Nillable().
			Comment("When the person last did something. Empty for a session that never locks, such as Prelude Studio's"),
		field.Time("revoked_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (RefreshToken) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("account", Account.Type).Ref("refresh_tokens").Field("account_id").Unique().Required(),
	}
}

func (RefreshToken) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("account_id", "revoked_at"),
		index.Fields("expires_at"),
	}
}
