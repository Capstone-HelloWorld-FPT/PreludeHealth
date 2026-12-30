package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"github.com/google/uuid"
)

type PendingLogEntry struct {
	ent.Schema
}

func (PendingLogEntry) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("account_id").Optional().Nillable(),
		field.Int64("acting_for_id").Optional().Nillable(),
		field.String("actor_role").Optional().Nillable().MaxLen(30),
		field.UUID("patient_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("episode_id", uuid.UUID{}).Optional().Nillable(),
		field.String("action").NotEmpty().MaxLen(128),
		field.String("result").NotEmpty().MaxLen(20),
		field.String("entity_type").Optional().Nillable().MaxLen(64),
		field.String("entity_id").Optional().Nillable().MaxLen(128),
		field.JSON("metadata", map[string]any{}).Default(map[string]any{}),
		field.Time("occurred_at").Immutable(),
		field.Bool("is_reported").Default(false),
	}
}
