package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

func toldVia(column string) ent.Field {
	return field.Enum(column).Values("app", "phone", "paper").Optional().Nillable()
}

type Complaint struct {
	ent.Schema
}

func (Complaint) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Enum("channel").Values("app", "counter", "phone"),
		field.String("sender_name").MaxLen(200),
		field.String("sender_phone").Optional().Nillable().MaxLen(20),
		field.Int64("sender_account_id").Optional().Nillable(),
		field.UUID("patient_id", uuidType).Optional().Nillable(),
		field.Enum("category").Values("clinical", "administrative"),
		field.Bool("is_about_head").Default(false),
		field.Text("content"),
		toldVia("wanted_via"),
		field.String("wanted_contact").Optional().Nillable().MaxLen(300),
		field.Time("received_on").SchemaType(dateColumn),
		field.Time("ack_due_on").SchemaType(dateColumn),
		field.Time("answer_due_on").SchemaType(dateColumn),
		field.Time("extended_due_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Text("extension_reason").Optional().Nillable(),
		toldVia("extension_told_via"),
		field.Time("extended_at").Optional().Nillable(),
		field.Enum("status").Values("received", "acknowledged", "answered").Default("received"),
		field.Time("acknowledged_at").Optional().Nillable(),
		field.Int64("acknowledged_by").Optional().Nillable(),
		toldVia("acknowledged_via"),
		field.Text("answer").Optional().Nillable(),
		field.Time("answered_at").Optional().Nillable(),
		field.Int64("answered_by").Optional().Nillable(),
		toldVia("answered_via"),
		field.Text("other_via_reason").Optional().Nillable(),
		field.Text("reroute_reason").Optional().Nillable(),
		field.Bool("is_reroute_reason_shared").Default(false),
		field.Int64("rerouted_by").Optional().Nillable(),
		field.Time("rerouted_at").Optional().Nillable(),
		field.Int("ack_reminders_sent").Default(0),
		field.Int("answer_reminders_sent").Default(0),
		field.Int64("created_by"),
		createdAt(),
	}
}

func (Complaint) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"complaints_answered_rule": `(status = 'answered') = (answered_at IS NOT NULL)`,
	})
}

func (Complaint) Edges() []ent.Edge {
	return []ent.Edge{
		optionalLink("sender", Account.Type, "sender_account_id"),
		optionalLink("patient", Patient.Type, "patient_id"),
		optionalLink("acknowledger", Account.Type, "acknowledged_by"),
		optionalLink("answerer", Account.Type, "answered_by"),
		optionalLink("rerouter", Account.Type, "rerouted_by"),
		link("creator", Account.Type, "created_by"),
	}
}

func (Complaint) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status", "answer_due_on"), index.Fields("sender_account_id"), index.Fields("patient_id")}
}
