package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// PracticeHours is a stretch of every week that somebody is registered to practise.
type PracticeHours struct {
	Place    string `json:"place" enum:"clinic,elsewhere"`
	Weekday  int    `json:"weekday" minimum:"1" maximum:"7" doc:"From 1, Monday, to 7, Sunday"`
	StartsAt string `json:"starts_at" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" example:"07:30"`
	EndsAt   string `json:"ends_at" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" example:"11:30"`
}

// PracticeRegistration is one version of what a doctor or therapist is registered to practise. The newest counts, and
// only its completion may change later.
type PracticeRegistration struct {
	ent.Schema
}

func (PracticeRegistration) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id").Immutable(),
		field.Int("version_no").Positive().Immutable(),
		field.Enum("employment").Values("permanent", "collaborator").Immutable(),
		field.String("license_no").MaxLen(50).Immutable(),
		field.Text("scope").Immutable(),
		// Saving a version copies these two to Doctor, which delegations read.
		field.Time("practising_since").SchemaType(dateColumn).Optional().Nillable().Immutable(),
		field.Time("license_expires_on").SchemaType(dateColumn).Optional().Nillable().Immutable(),
		field.String("other_workplace").MaxLen(500).Optional().Nillable().Immutable(),
		field.JSON("hours", []PracticeHours{}).Immutable(),
		// Nil until the health authority has completed the registration.
		field.Time("completed_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Int64("created_by").Immutable(),
		createdAt(),
	}
}

func (PracticeRegistration) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("account", Account.Type).Field("account_id").Unique().Required().Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.To("creator", Account.Type).Field("created_by").Unique().Required().Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
	}
}

func (PracticeRegistration) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id", "version_no").Unique()}
}

func (PracticeRegistration) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"practice_registrations_dates_rule": `license_expires_on >= practising_since`,
	})
}

// PracticeReport is something the clinic has to tell the health authority about who practises here.
type PracticeReport struct {
	ent.Schema
}

func (PracticeReport) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id").Immutable(),
		field.Enum("kind").Values("joined", "changed", "left").Immutable(),
		// Nil when only the hours changed and the clinic hasn't set how many days it has.
		field.Time("due_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Time("reported_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Int("reminders_sent").NonNegative().Default(0),
		createdAt(),
	}
}

func (PracticeReport) Edges() []ent.Edge {
	return []ent.Edge{edge.To("account", Account.Type).Field("account_id").Unique().Required().Immutable().
		Annotations(entsql.OnDelete(entsql.NoAction))}
}

func (PracticeReport) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id")}
}
