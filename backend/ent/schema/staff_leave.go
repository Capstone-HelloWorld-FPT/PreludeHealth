package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// StaffLeave is a member of staff leaving: their work is handed over before their access to it ends.
type StaffLeave struct {
	ent.Schema
}

func (StaffLeave) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id"),
		field.Time("last_day").SchemaType(dateColumn),
		field.Text("note").Optional().Nillable(),
		// Set while nobody may book them, because nobody has taken over yet.
		field.Time("suspended_at").Optional().Nillable(),
		field.Time("completed_at").Optional().Nillable(),
		field.Time("cancelled_at").Optional().Nillable(),
		field.Int64("created_by"),
		createdAt(),
	}
}

func (StaffLeave) Edges() []ent.Edge {
	return []ent.Edge{
		link("account", Account.Type, "account_id"),
		link("creator", Account.Type, "created_by"),
	}
}

func (StaffLeave) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id")}
}
