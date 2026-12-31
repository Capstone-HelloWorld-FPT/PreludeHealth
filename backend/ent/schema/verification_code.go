package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type VerificationCode struct {
	ent.Schema
}

func (VerificationCode) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("account_id"),
		field.String("purpose").Default("email_verification").MaxLen(64),
		field.String("code_hash").NotEmpty().Sensitive(),
		field.String("new_email").Optional().Nillable().Comment("What the account's email becomes, for a change of it"),
		field.Int16("attempts").Default(0),
		field.Time("expires_at"),
		field.Time("consumed_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (VerificationCode) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("account", Account.Type).Ref("verification_codes").Field("account_id").Unique().Required(),
	}
}

func (VerificationCode) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("account_id", "purpose", "consumed_at"),
		index.Fields("code_hash"),
	}
}
