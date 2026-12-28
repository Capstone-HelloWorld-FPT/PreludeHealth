package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

var uuidType = uuid.UUID{}

// StudioAuthorization is a one-time code that Prelude Studio trades for a session. Spending it deletes it.
type StudioAuthorization struct {
	ent.Schema
}

func (StudioAuthorization) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("account_id"),
		field.String("code_hash").NotEmpty().Unique().Sensitive(),
		field.String("code_challenge").NotEmpty().MaxLen(43),
		field.Time("expires_at"),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (StudioAuthorization) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("account", Account.Type).Field("account_id").Unique().Required().
			Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

func (StudioAuthorization) Indexes() []ent.Index {
	return []ent.Index{index.Fields("expires_at")}
}
