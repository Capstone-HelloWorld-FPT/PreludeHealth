package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Clinical records use UUIDv7: they sort by creation, and a leaked link doesn't say how many patients there are.
func recordID() ent.Field {
	return field.UUID("id", uuidType).Default(func() uuid.UUID { return uuid.Must(uuid.NewV7()) }).Immutable()
}

func createdAt() ent.Field { return field.Time("created_at").Default(time.Now).Immutable() }

// link is a foreign key that keeps its target from being deleted: a clinical record never loses who it is about, or
// who wrote it.
func link(name string, target any, column string) ent.Edge {
	return edge.To(name, target).Field(column).Unique().Required().Annotations(entsql.OnDelete(entsql.NoAction))
}

func optionalLink(name string, target any, column string) ent.Edge {
	return edge.To(name, target).Field(column).Unique().Annotations(entsql.OnDelete(entsql.NoAction))
}

// Patient holds only what treatment needs. The account is missing until the patient uses the application.
type Patient struct {
	ent.Schema
}

func (Patient) Fields() []ent.Field {
	return []ent.Field{
		field.Text("training_address").Optional().Nillable(),
		// Set once somebody brings news of the death; cleared when the news was wrong.
		field.Time("reported_dead_at").Optional().Nillable(),
		recordID(),
		field.Int64("account_id").Optional().Nillable().Unique(),
		field.String("first_name").MaxLen(100),
		field.String("middle_name").Optional().Nillable().MaxLen(100),
		field.String("last_name").MaxLen(100),
		field.Time("date_of_birth").SchemaType(dateColumn).Optional().Nillable(),
		field.Enum("biological_sex").Values("male", "female", "intersex").Optional().Nillable(),
		field.String("phone").Optional().Nillable().MaxLen(20),
		// When they agreed to use the application. Without it they are phoned instead.
		field.Time("app_agreed_at").Optional().Nillable(),
		// The relative who signs until a doctor has assessed whether the patient can decide.
		field.String("contact_name").Optional().Nillable().MaxLen(200),
		field.Enum("contact_kind").Values("relative", "volunteer").Optional().Nillable(),
		field.Time("capacity_flagged_at").Optional().Nillable(),
		field.Int64("capacity_flagged_by").Optional().Nillable(),
		field.Enum("capacity_flag_source").Values("reception", "turned_18").Optional().Nillable(),
		field.Int64("created_by"),
		createdAt(),
	}
}

func (Patient) Edges() []ent.Edge {
	return []ent.Edge{
		optionalLink("account", Account.Type, "account_id"),
		link("creator", Account.Type, "created_by"),
		optionalLink("capacity_flagger", Account.Type, "capacity_flagged_by"),
		edge.From("episodes", TreatmentEpisode.Type).Ref("patient"),
	}
}

type CapacityAssessment struct {
	ent.Schema
}

func (CapacityAssessment) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType).Immutable(),
		field.Bool("can_decide").Immutable(),
		field.String("reason").MaxLen(1000).Immutable(),
		field.Int64("assessed_by").Immutable(),
		field.UUID("visit_id", uuidType).Optional().Nillable().Immutable(),
		field.Time("assessed_at").Immutable(),
	}
}

func (CapacityAssessment) Edges() []ent.Edge {
	noAction := entsql.OnDelete(entsql.NoAction)
	return []ent.Edge{
		edge.To("patient", Patient.Type).Field("patient_id").Unique().Required().Immutable().Annotations(noAction),
		edge.To("assessor", Account.Type).Field("assessed_by").Unique().Required().Immutable().Annotations(noAction),
		edge.To("visit", Visit.Type).Field("visit_id").Unique().Immutable().Annotations(noAction),
	}
}

func (CapacityAssessment) Indexes() []ent.Index {
	return []ent.Index{index.Fields("patient_id", "assessed_at")}
}

type Representative struct {
	ent.Schema
}

func (Representative) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.Int64("account_id").Optional().Nillable(),
		field.String("full_name").MaxLen(200),
		field.Enum("kind").Values("patient_chosen", "family_chosen", "legal", "organization").Optional().Nillable(),
		field.Enum("paper_kind").Values(
			"patient_letter", "family_letter", "power_of_attorney", "birth_certificate", "guardianship_decision",
			"court_decision", "organization_letter",
		).Optional().Nillable(),
		field.String("relationship").Optional().Nillable().MaxLen(100),
		field.String("organization_name").Optional().Nillable().MaxLen(200),
		field.Time("date_of_birth").SchemaType(dateColumn).Optional().Nillable(),
		field.String("phone").Optional().Nillable().MaxLen(20),
		field.UUID("paper_file_id", uuidType).Optional().Nillable(),
		field.UUID("identity_file_id", uuidType).Optional().Nillable(),
		field.Int64("created_by").Optional().Nillable(),
		field.Time("ended_at").Optional().Nillable(),
		field.Int64("ended_by").Optional().Nillable(),
		field.Enum("end_reason").Values("replaced", "patient_decides", "stopped").Optional().Nillable(),
		field.String("end_note").Optional().Nillable().MaxLen(1000),
		createdAt(),
	}
}

func (Representative) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		optionalLink("account", Account.Type, "account_id"),
		optionalLink("paper_file", Upload.Type, "paper_file_id"),
		optionalLink("identity_file", Upload.Type, "identity_file_id"),
		optionalLink("creator", Account.Type, "created_by"),
		optionalLink("ender", Account.Type, "ended_by"),
	}
}

func (Representative) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("patient_id"),
		index.Fields("patient_id").Unique().StorageKey("representatives_one_active").
			Annotations(entsql.IndexWhere("(ended_at IS NULL)")),
	}
}

// TreatmentEpisode is one stay for one condition, from admission to discharge.
type TreatmentEpisode struct {
	ent.Schema
}

func (TreatmentEpisode) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.String("condition_code").MaxLen(20),
		field.Enum("status").Values("admitted", "discharged", "cancelled").Default("admitted"),
		field.Time("admitted_at").Default(time.Now),
		// Set while a hospital stay interrupts the treatment.
		field.Time("hospitalized_at").Optional().Nillable(),
		// The last day the staff were told that the patient stopped exercising.
		field.Time("skip_streak_told_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Time("skip_rate_told_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Bool("is_long_stay_told").Default(false),
		// Set when this treatment goes on from one that stopped not long ago.
		field.UUID("continues_episode_id", uuidType).Optional().Nillable(),
		field.Time("closed_at").Optional().Nillable(),
	}
}

func (TreatmentEpisode) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		edge.From("assignments", Assignment.Type).Ref("episode"),
		edge.From("closures", EpisodeClosure.Type).Ref("episode"),
	}
}

func (TreatmentEpisode) Indexes() []ent.Index {
	return []ent.Index{index.Fields("patient_id")}
}

// EpisodeClosure is one attempt to end a treatment. Ending it early takes a notice and somebody's approval, and the
// patient may come back until then.
type EpisodeClosure struct {
	ent.Schema
}

func (EpisodeClosure) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Enum("reason").Values(
			"completed", "transferred", "patient_stopped", "lost_contact", "doctor_stopped", "out_of_scope", "condition_changed", "deceased",
		),
		// approved: the doctor may stop, but the notice is still running.
		field.Enum("status").Values("pending", "approved", "closed", "withdrawn", "rejected").Default("pending"),
		field.Text("summary"),
		// The patient signed on paper that they stop against advice.
		field.Bool("is_commitment_signed").Default(false),
		// The completed checklist: each item and, when it is missing, why.
		field.JSON("checklist", []map[string]string{}).Optional(),
		field.Time("follow_up_on").SchemaType(dateColumn).Optional().Nillable(),
		// The first day it may end, once the notice has run.
		field.Time("due_on").SchemaType(dateColumn).Optional().Nillable(),
		field.Bool("is_due_told").Default(false),
		field.Int64("requested_by"),
		createdAt(),
		field.Int64("decided_by").Optional().Nillable(),
		field.Text("decision_note").Optional().Nillable(),
		field.Time("decided_at").Optional().Nillable(),
	}
}

func (EpisodeClosure) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("requester", Account.Type, "requested_by"),
		optionalLink("decider", Account.Type, "decided_by"),
	}
}

func (EpisodeClosure) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("episode_id").Unique().StorageKey("episode_closures_one_open").
			Annotations(entsql.IndexWhere("(((status)::text = 'pending'::text) OR ((status)::text = 'approved'::text))")),
	}
}
