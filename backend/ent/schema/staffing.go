package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

func skill(name string) ent.Field {
	return field.Enum(name).Values("physical", "occupational", "speech")
}

// Doctor is what being a doctor adds to an account. Permissions still decide what each account may do.
type Doctor struct {
	ent.Schema
}

func (Doctor) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id"),
		field.Int64("account_id").Unique(),
		// How many open episodes the doctor takes. Zero, the default, means none.
		field.Int("max_patients").NonNegative().Default(0),
		// Since when they practise rehabilitation. Nil without a licence for it.
		field.Time("practising_since").SchemaType(dateColumn).Optional().Nillable(),
		// Nil when the licence has no last day.
		field.Time("license_expires_on").SchemaType(dateColumn).Optional().Nillable(),
	}
}

func (Doctor) Edges() []ent.Edge {
	return []ent.Edge{edge.To("account", Account.Type).Field("account_id").Unique().Required().
		Annotations(entsql.OnDelete(entsql.Cascade))}
}

// TherapistSkill makes an account a therapist: one row for each skill they have.
type TherapistSkill struct {
	ent.Schema
}

func (TherapistSkill) Fields() []ent.Field {
	return []ent.Field{field.Int64("id"), field.Int64("therapist_id"), skill("skill")}
}

func (TherapistSkill) Edges() []ent.Edge {
	return []ent.Edge{edge.To("therapist", Account.Type).Field("therapist_id").Unique().Required().
		Annotations(entsql.OnDelete(entsql.Cascade))}
}

func (TherapistSkill) Indexes() []ent.Index {
	return []ent.Index{index.Fields("therapist_id", "skill").Unique()}
}

// Shift is a confirmed stretch of work of one doctor or therapist, cut into slots that patients book. It keeps the
// clinic's slot numbers of the day it was made, so changing them later never moves a booking.
type Shift struct {
	ent.Schema
}

func (Shift) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id"),
		field.Time("starts_at"),
		field.Time("ends_at"),
		field.Int("slot_minutes").Positive(),
		field.Int("places").Positive(),
		// Nil while it is a draft: nobody is chosen for it or booked into it.
		field.Time("confirmed_at").Optional().Nillable(),
		// When a collaborator said that they don't work elsewhere then.
		field.Time("no_conflict_at").Optional().Nillable(),
		field.Time("cancelled_at").Optional().Nillable(),
		field.Int64("created_by"),
		createdAt(),
	}
}

func (Shift) Edges() []ent.Edge {
	return []ent.Edge{
		link("account", Account.Type, "account_id"),
		link("creator", Account.Type, "created_by"),
	}
}

func (Shift) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id", "starts_at"), index.Fields("starts_at")}
}

func (Shift) Annotations() []schema.Annotation {
	return checks(map[string]string{"shifts_time_rule": `ends_at > starts_at`})
}

// Availability is when a collaborator can work at the clinic. Their shifts stay within it.
type Availability struct {
	ent.Schema
}

func (Availability) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id"),
		field.Time("starts_at"),
		field.Time("ends_at"),
		createdAt(),
	}
}

func (Availability) Edges() []ent.Edge {
	return []ent.Edge{link("account", Account.Type, "account_id")}
}

func (Availability) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id", "starts_at"), index.Fields("starts_at")}
}

func (Availability) Annotations() []schema.Annotation {
	return checks(map[string]string{"availabilities_time_rule": `ends_at > starts_at`})
}

// TherapyOrder is a doctor's order for therapy or an assessment.
type TherapyOrder struct {
	ent.Schema
}

func (TherapyOrder) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Int64("doctor_id"),
		field.UUID("roadmap_version_id", uuidType).Optional().Nillable(),
		field.Enum("kind").Values("therapy", "assessment"),
		skill("skill"),
		field.Int("session_count").Optional().Nillable(),
		field.Int64("preferred_therapist_id").Optional().Nillable(),
		// Waiting: nobody is assigned yet.
		field.Enum("status").Values("waiting", "assigned", "completed", "cancelled").Default("waiting"),
		field.Time("ended_at").Optional().Nillable(),
		field.Time("waiting_reminded_at").Optional().Nillable(),
		createdAt(),
	}
}

func (TherapyOrder) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("doctor", Account.Type, "doctor_id"),
		optionalLink("roadmap_version", RoadmapVersion.Type, "roadmap_version_id"),
		optionalLink("preferred_therapist", Account.Type, "preferred_therapist_id"),
	}
}

func (TherapyOrder) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id", "created_at")}
}

// Assignment puts one doctor or one therapist on an episode. Who is assigned never changes; only its handover note,
// therapist-change request and end may change later.
type Assignment struct {
	ent.Schema
}

func (Assignment) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		// The main doctor, or the therapist responsible for the skill. Never both.
		field.Int64("doctor_id").Optional().Nillable(),
		field.Int64("therapist_id").Optional().Nillable(),
		field.Enum("skill").Values("physical", "occupational", "speech").Optional().Nillable(),
		field.UUID("order_id", uuidType).Optional().Nillable(),
		// For scoring only: no treatment, and no place in the limit of one therapist per skill.
		field.Bool("is_assessment_only").Default(false),
		field.Text("handover_note").Optional().Nillable(),
		field.Time("change_requested_at").Optional().Nillable(),
		field.Text("change_request_reason").Optional().Nillable(),
		field.Int64("change_requested_by").Optional().Nillable(),
		field.Time("started_at").Default(time.Now),
		field.Time("ended_at").Optional().Nillable(),
		field.Text("end_reason").Optional().Nillable(),
		field.Int64("created_by"),
		field.Int64("approved_by").Optional().Nillable(),
	}
}

func (Assignment) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		optionalLink("doctor", Account.Type, "doctor_id"),
		optionalLink("therapist", Account.Type, "therapist_id"),
		optionalLink("order", TherapyOrder.Type, "order_id"),
		optionalLink("change_requester", Account.Type, "change_requested_by"),
		link("creator", Account.Type, "created_by"),
		optionalLink("approver", Account.Type, "approved_by"),
	}
}

func (Assignment) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("episode_id"),
		index.Fields("doctor_id"),
		index.Fields("therapist_id"),
		index.Fields("episode_id").Unique().StorageKey("assignments_one_main_doctor").
			Annotations(entsql.IndexWhere("((ended_at IS NULL) AND (doctor_id IS NOT NULL))")),
		index.Fields("episode_id", "skill").Unique().StorageKey("assignments_one_therapist_per_skill").
			Annotations(entsql.IndexWhere("((ended_at IS NULL) AND (therapist_id IS NOT NULL) AND (NOT is_assessment_only))")),
	}
}

func (Assignment) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"assignments_one_assignee_rule":   `(doctor_id IS NULL) <> (therapist_id IS NULL)`,
		"assignments_skill_rule":          `(therapist_id IS NULL) = (skill IS NULL)`,
		"assignments_change_request_rule": `((change_requested_at IS NULL) = (change_request_reason IS NULL)) AND ((change_requested_at IS NULL) = (change_requested_by IS NULL)) AND ((change_requested_at IS NULL) OR (therapist_id IS NOT NULL))`,
	})
}

// DoctorChange is a request to give an episode another main doctor.
type DoctorChange struct {
	ent.Schema
}

func (DoctorChange) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Int64("from_account_id"),
		field.Int64("to_account_id"),
		field.Text("reason"),
		field.Enum("status").Values("pending", "approved", "rejected").Default("pending"),
		field.Int64("requested_by"),
		field.Text("handover_note").Optional().Nillable(),
		field.Int64("handover_by").Optional().Nillable(),
		field.Int64("decided_by").Optional().Nillable(),
		field.Text("decision_reason").Optional().Nillable(),
		field.Time("decided_at").Optional().Nillable(),
		createdAt(),
	}
}

func (DoctorChange) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("from_account", Account.Type, "from_account_id"),
		link("to_account", Account.Type, "to_account_id"),
		link("requester", Account.Type, "requested_by"),
		optionalLink("handover_writer", Account.Type, "handover_by"),
		optionalLink("decider", Account.Type, "decided_by"),
	}
}

func (DoctorChange) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("created_at"),
		index.Fields("episode_id").Unique().StorageKey("doctor_changes_one_pending").
			Annotations(entsql.IndexWhere("((status)::text = 'pending'::text)")),
	}
}
