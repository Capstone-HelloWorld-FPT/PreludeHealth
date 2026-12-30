package schema

import (
	"encoding/json"

	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type DataRequest struct {
	ent.Schema
}

func (DataRequest) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Enum("subject").Values("patient", "account"),
		field.UUID("patient_id", uuidType).Optional().Nillable(),
		field.Int64("account_id").Optional().Nillable(),
		field.Enum("requester_kind").Values("patient", "representative", "account_owner"),
		field.String("requester_name").MaxLen(200),
		field.Int64("requester_account_id").Optional().Nillable(),
		field.UUID("representative_id", uuidType).Optional().Nillable(),
		field.Enum("channel").Values("app", "counter"),
		field.Bool("is_identity_checked").Default(false),
		field.Enum("kind").Values("access", "correct", "provide", "restrict", "object", "erase"),
		field.Enum("about").Values("administrative", "clinical", "account", "files"),
		field.Text("details"),
		field.Time("received_on").SchemaType(dateColumn),
		field.Time("ack_due_on").SchemaType(dateColumn),
		field.Time("due_on").SchemaType(dateColumn),
		field.Bool("needs_outside_party").Default(false),
		field.Time("extended_due_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Text("extension_reason").Optional().Nillable(),
		toldVia("extension_told_via"),
		field.Time("extended_at").Optional().Nillable(),
		field.Enum("status").Values("received", "in_progress", "answered").Default("received"),
		field.Enum("handler").Values("reception", "main_doctor", "admin"),
		field.Text("handler_reason").Optional().Nillable(),
		field.Bool("is_handler_reason_shared").Default(false),
		field.Int64("handler_changed_by").Optional().Nillable(),
		field.Time("handler_changed_at").Optional().Nillable(),
		field.Text("plan").Optional().Nillable(),
		field.Time("acknowledged_at").Optional().Nillable(),
		field.Int64("acknowledged_by").Optional().Nillable(),
		toldVia("acknowledged_via"),
		field.Enum("outcome").Values("done", "partly_done", "refused").Optional().Nillable(),
		field.Text("answer").Optional().Nillable(),
		field.JSON("kept", json.RawMessage{}).Optional(),
		field.Strings("erased").Optional(),
		field.Time("answered_at").Optional().Nillable(),
		field.Int64("answered_by").Optional().Nillable(),
		toldVia("answered_via"),
		field.Int("ack_reminders_sent").Default(0),
		field.Int("answer_reminders_sent").Default(0),
		field.Int64("created_by"),
		createdAt(),
	}
}

func (DataRequest) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"data_requests_answered_rule": `(status = 'answered') = (answered_at IS NOT NULL)`,
		"data_requests_subject_rule": `(subject = 'patient') = (patient_id IS NOT NULL)
			AND (subject = 'account') = (account_id IS NOT NULL)`,
	})
}

func (DataRequest) Edges() []ent.Edge {
	return []ent.Edge{
		optionalLink("patient", Patient.Type, "patient_id"),
		optionalLink("account", Account.Type, "account_id"),
		optionalLink("requester", Account.Type, "requester_account_id"),
		optionalLink("representative", Representative.Type, "representative_id"),
		optionalLink("handler_changer", Account.Type, "handler_changed_by"),
		optionalLink("acknowledger", Account.Type, "acknowledged_by"),
		optionalLink("answerer", Account.Type, "answered_by"),
		link("creator", Account.Type, "created_by"),
	}
}

func (DataRequest) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status", "due_on"),
		index.Fields("patient_id"),
		index.Fields("account_id"),
		index.Fields("requester_account_id"),
	}
}
