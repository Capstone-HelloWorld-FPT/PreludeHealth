package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// AccessLog is the append-only audit log protected from UPDATE/DELETE by PostgreSQL triggers.
type AccessLog struct {
	ent.Schema
}

func (AccessLog) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		field.Int64("account_id").Optional().Nillable(),
		// Whose lent permission the account used, when it stood in for the department head.
		field.Int64("acting_for_id").Optional().Nillable(),
		// What the account was to the patient, such as main_doctor.
		field.String("actor_role").Optional().Nillable().MaxLen(30),
		field.UUID("patient_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("episode_id", uuid.UUID{}).Optional().Nillable(),
		field.String("action").NotEmpty().MaxLen(128),
		field.Enum("result").Values("allowed", "denied").Default("allowed"),
		field.String("entity_type").Optional().Nillable().MaxLen(64),
		field.String("entity_id").Optional().Nillable().MaxLen(128),
		field.JSON("metadata", map[string]any{}).Default(map[string]any{}),
		field.Time("occurred_at").Default(time.Now).Immutable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (AccessLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("account_id"),
		index.Fields("patient_id"),
		index.Fields("action"),
		index.Fields("occurred_at"),
	}
}
