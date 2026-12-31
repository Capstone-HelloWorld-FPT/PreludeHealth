package schema

import (
	"encoding/json"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ClinicSetting is one version of a number or choice the clinic decides. A change is a new row.
type ClinicSetting struct {
	ent.Schema
}

func (ClinicSetting) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id"),
		field.String("key").MaxLen(50).Immutable(),
		field.Int("version_no").Positive().Immutable(),
		field.JSON("value", json.RawMessage{}).Immutable(),
		field.String("reason").Optional().Nillable().MaxLen(500).Immutable(),
		field.Int64("changed_by").Immutable(),
		createdAt(),
	}
}

func (ClinicSetting) Edges() []ent.Edge {
	return []ent.Edge{edge.To("changer", Account.Type).Field("changed_by").Unique().Required().Immutable().
		Annotations(entsql.OnDelete(entsql.NoAction))}
}

func (ClinicSetting) Indexes() []ent.Index {
	return []ent.Index{index.Fields("key", "version_no").Unique()}
}

// Notification is what an account reads inside the application. It never holds a diagnosis, exercise, result or code.
type Notification struct {
	ent.Schema
}

func (Notification) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id").Immutable(),
		// Such as roadmap.approved, so the application can open the right screen.
		field.String("type").MaxLen(50).Immutable(),
		field.String("title").MaxLen(200).Immutable(),
		field.Text("body").Immutable(),
		field.Time("read_at").Optional().Nillable(),
		field.Time("emailed_at").Optional().Nillable(),
		createdAt(),
	}
}

func (Notification) Edges() []ent.Edge {
	return []ent.Edge{edge.To("account", Account.Type).Field("account_id").Unique().Required().Immutable().
		Annotations(entsql.OnDelete(entsql.Cascade))}
}

func (Notification) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("account_id", "id"),
		index.Fields("created_at").StorageKey("notifications_not_emailed").
			Annotations(entsql.IndexWhere("(emailed_at IS NULL)")),
	}
}

// DataBreach is a leak of personal data, and when each party was told.
type DataBreach struct {
	ent.Schema
}

func (DataBreach) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Time("detected_at"),
		field.Int64("reported_by"),
		field.Bool("is_attack").Default(false),
		field.Text("data_kinds"),
		field.Int("affected_count").NonNegative().Optional().Nillable(),
		field.Text("consequences").Optional().Nillable(),
		field.Text("actions_taken").Optional().Nillable(),
		// How serious it is, in the words of whoever may conclude it.
		field.Text("breach_level").Optional().Nillable(),
		field.Int64("concluded_by").Optional().Nillable(),
		field.Time("concluded_at").Optional().Nillable(),
		field.Time("attack_reported_at").Optional().Nillable(),
		field.Time("authority_notified_at").Optional().Nillable(),
		field.Time("patients_notified_at").Optional().Nillable(),
		field.Time("resolved_at").Optional().Nillable(),
		field.Int("attack_reminders_sent").Default(0),
		field.Int("authority_reminders_sent").Default(0),
		field.Int("patient_reminders_sent").Default(0),
		createdAt(),
	}
}

func (DataBreach) Edges() []ent.Edge {
	return []ent.Edge{
		link("reporter", Account.Type, "reported_by"),
		optionalLink("concluder", Account.Type, "concluded_by"),
	}
}

// ClientRequest remembers the outcome of a request under the key the client chose, so sending it again repeats nothing.
type ClientRequest struct {
	ent.Schema
}

func (ClientRequest) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id"),
		field.Int64("account_id").Immutable(),
		field.UUID("client_key", uuidType).Immutable(),
		field.String("action").MaxLen(40).Immutable(),
		// Only the ID of what it made, never patient data. Nil only inside the transaction that makes it.
		field.UUID("outcome_id", uuidType).Optional().Nillable(),
		createdAt(),
	}
}

func (ClientRequest) Edges() []ent.Edge {
	return []ent.Edge{edge.To("account", Account.Type).Field("account_id").Unique().Required().Immutable().
		Annotations(entsql.OnDelete(entsql.Cascade))}
}

func (ClientRequest) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id", "client_key").Unique()}
}
