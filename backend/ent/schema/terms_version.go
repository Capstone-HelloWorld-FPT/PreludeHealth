package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// TermsVersion is one published text of the terms of use. It never changes and is never deleted.
type TermsVersion struct {
	ent.Schema
}

func (TermsVersion) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int("version_no").Positive().Immutable(),
		field.Text("content").Immutable(),
		// What is different from the version before. The first one has none.
		field.Text("changes").Optional().Nillable().Immutable(),
		// Until this day the version before stays in force.
		field.Time("effective_on").SchemaType(dateColumn).Immutable(),
		// Nobody published the first version: it came with the application.
		field.Int64("published_by").Optional().Nillable(),
		createdAt(),
	}
}

func (TermsVersion) Edges() []ent.Edge {
	return []ent.Edge{optionalLink("publisher", Account.Type, "published_by")}
}

func (TermsVersion) Indexes() []ent.Index {
	return []ent.Index{index.Fields("version_no").Unique()}
}
