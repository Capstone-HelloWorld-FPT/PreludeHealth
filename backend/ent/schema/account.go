package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type Account struct {
	ent.Schema
}

func (Account) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.String("first_name").NotEmpty().MaxLen(100),
		field.String("middle_name").Optional().Nillable().MaxLen(100),
		field.String("last_name").NotEmpty().MaxLen(100),
		field.Enum("biological_sex").Values("male", "female", "intersex").Optional().Nillable(),
		field.Time("date_of_birth").SchemaType(map[string]string{dialect.Postgres: "date"}).Optional().Nillable(),
		field.String("email").NotEmpty().Unique().MaxLen(255),
		field.Time("email_verified_at").Optional().Nillable(),
		field.String("password").NotEmpty().Sensitive(),
		// The terms of use they accepted. Staff accept none for their work.
		field.String("terms_version").Optional().Nillable().MaxLen(20),
		field.Time("terms_accepted_at").Optional().Nillable(),
		field.String("avatar_path").Optional().Nillable().MaxLen(512),
		field.Enum("status").Values("active", "suspended").Default("active"),
		// Since when they may no longer work here. They still sign in and see their own record.
		field.Time("work_locked_at").Optional().Nillable(),
		field.Int16("failed_login_count").Default(0),
		field.Time("locked_until").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Account) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("refresh_tokens", RefreshToken.Type),
		edge.To("verification_codes", VerificationCode.Type),
		edge.To("account_roles", AccountRole.Type),
		edge.To("created_guidelines", Guideline.Type).Annotations(entsql.OnDelete(entsql.SetNull)),
		edge.To("uploaded_guideline_files", GuidelineFile.Type).Annotations(entsql.OnDelete(entsql.SetNull)),
	}
}

func (Account) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status"),
	}
}
