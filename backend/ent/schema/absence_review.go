package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AbsenceReview is what the main doctor decided about a patient who stopped coming, when it isn't to start closing.
type AbsenceReview struct {
	ent.Schema
}

func (AbsenceReview) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Enum("direction").Values("contact_more", "tell_head"),
		field.Text("reason"),
		field.Time("contact_by").SchemaType(dateColumn).Optional().Nillable(),
		field.Int64("created_by"),
		// The head's answer to tell_head.
		field.Bool("is_head_agreed").Optional().Nillable(),
		field.Text("head_note").Optional().Nillable(),
		field.Int64("head_by").Optional().Nillable(),
		field.Time("head_at").Optional().Nillable(),
		createdAt(),
	}
}

func (AbsenceReview) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("creator", Account.Type, "created_by"),
		optionalLink("head", Account.Type, "head_by"),
	}
}

func (AbsenceReview) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id")}
}
