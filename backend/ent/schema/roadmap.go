package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Technique is an exercise the clinic offers.
type Technique struct {
	ent.Schema
}

func (Technique) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.String("code").MaxLen(20).Unique(),
		field.String("name").MaxLen(200),
		skill("skill"),
		// In use once the clinic approved it. Its rules are fixed in code, by its code.
		field.Bool("is_active").Default(true),
		field.Int("approved_rules_version").Optional().Nillable(),
		// Where the exercise is described, such as a procedure and its page.
		field.String("reference").Default("").MaxLen(300),
		// How long the reference says a session of it takes. Only a hint: the doctor writes the dose.
		field.String("usual_time").Default("").MaxLen(100),
		field.Int64("reviewed_by").Optional().Nillable(),
		field.Time("reviewed_at").Optional().Nillable(),
		// The guideline passage it comes from.
		field.Int64("guideline_chunk_id").Optional().Nillable(),
	}
}

func (Technique) Edges() []ent.Edge {
	return []ent.Edge{
		optionalLink("source", GuidelineChunk.Type, "guideline_chunk_id"),
		optionalLink("reviewer", Account.Type, "reviewed_by"),
	}
}

// RoadmapVersion is an episode's roadmap at one point. A change is a new version; only its approval, pause and review
// may change later.
type RoadmapVersion struct {
	ent.Schema
}

func (RoadmapVersion) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Int("version_no").Positive(),
		field.Text("name").Optional().Nillable(),
		// Outdated: the examination or a source changed, so the draft can't be approved any more. Archived: it was in use
		// until a newer version replaced it. Superseded: the doctor saved the draft again, as the next version.
		field.Enum("status").Values("draft", "approved", "rejected", "outdated", "archived", "superseded").Default("draft"),
		field.Enum("source").Values("doctor", "ai").Default("doctor"),
		field.Text("rejection_reason").Optional().Nillable(),
		// The examination it was drafted from, then the one checked at approval.
		field.UUID("clinical_record_id", uuidType),
		field.UUID("based_on_version_id", uuidType).Optional().Nillable(),
		// The version whose treatment consents also cover this one, because this one adds no technique or risk.
		field.UUID("consent_root_id", uuidType).Optional().Nillable(),
		field.Int64("created_by").Optional().Nillable(),
		field.Int64("approved_by").Optional().Nillable(),
		field.Time("approved_at").Optional().Nillable(),
		field.Time("clinic_asked_at").Optional().Nillable(),
		field.Time("paused_at").Optional().Nillable(),
		field.Text("pause_reason").Optional().Nillable(),
		// The examination that paused it for a suspected new stroke; only a later one may resume it.
		field.UUID("paused_by_record_id", uuidType).Optional().Nillable(),
		field.Time("needs_review_at").Optional().Nillable(),
		field.Text("review_reason").Optional().Nillable(),
		field.Text("review_note").Optional().Nillable(),
		field.Time("reviewed_at").Optional().Nillable(),
		field.Int("reminders_sent").Default(0),
		field.JSON("exercise_groups", []GroupedExercise{}).Optional(),
		field.Time("waiting_since").Optional().Nillable(),
		field.JSON("dropped_suggestions", []DroppedSuggestion{}).Optional(),
		createdAt(),
	}
}

func (RoadmapVersion) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("clinical_record", ClinicalRecord.Type, "clinical_record_id"),
		optionalLink("pausing_record", ClinicalRecord.Type, "paused_by_record_id"),
		optionalLink("creator", Account.Type, "created_by"),
		optionalLink("approver", Account.Type, "approved_by"),
		edge.To("later_versions", RoadmapVersion.Type).Annotations(entsql.OnDelete(entsql.NoAction)).
			From("based_on_version").Field("based_on_version_id").Unique(),
		edge.To("covered_versions", RoadmapVersion.Type).Annotations(entsql.OnDelete(entsql.NoAction)).
			From("consent_root").Field("consent_root_id").Unique(),
	}
}

func (RoadmapVersion) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("episode_id", "version_no").Unique(),
		index.Fields("consent_root_id"),
		index.Fields("episode_id").Unique().StorageKey("roadmap_versions_one_approved").
			Annotations(entsql.IndexWhere("((status)::text = 'approved'::text)")),
	}
}

// RoadmapItem is one exercise of a roadmap version.
type RoadmapItem struct {
	ent.Schema
}

func (RoadmapItem) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("roadmap_version_id", uuidType),
		field.UUID("technique_id", uuidType),
		field.String("body_region").Default("").MaxLen(20),
		field.String("title").MaxLen(200),
		field.Int("position").NonNegative(),
		// Compared with the version it is based on.
		field.Enum("change").Values("new", "kept", "changed").Default("new"),
		field.Enum("origin").Values("ai", "doctor").Default("doctor"),
		field.Text("ai_reason").Optional().Nillable(),
		// Only a doctor writes the dose, and approval needs it. The system never fills it in.
		field.Text("dose").Optional().Nillable(),
		field.String("frequency").Optional().Nillable(),
		field.Text("stop_signs").Optional().Nillable(),
		// Nil until the approval groups it. Caution needs the doctor's note on how to stay safe.
		field.Enum("fit_group").Values("suitable", "caution").Optional().Nillable(),
		field.Text("group_reason").Optional().Nillable(),
		field.Text("safety_note").Optional().Nillable(),
		field.Bool("is_self_checked").Default(false),
		field.Bool("is_home").Default(false),
		// From 1 for Monday to 7 for Sunday.
		field.JSON("home_days", []int{}).Default([]int{}),
		field.Int("home_times_per_day").Optional().Nillable(),
		field.Text("home_support").Optional().Nillable(),
		field.Text("home_stop_when").Optional().Nillable(),
	}
}

func (RoadmapItem) Edges() []ent.Edge {
	return []ent.Edge{
		link("roadmap_version", RoadmapVersion.Type, "roadmap_version_id"),
		link("technique", Technique.Type, "technique_id"),
	}
}

func (RoadmapItem) Indexes() []ent.Index {
	return []ent.Index{index.Fields("roadmap_version_id", "technique_id", "body_region").Unique()}
}

// RoadmapCitation is the guideline passage an exercise rests on.
type RoadmapCitation struct {
	ent.Schema
}

func (RoadmapCitation) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("roadmap_item_id", uuidType),
		field.Int64("guideline_chunk_id"),
		field.Text("quote"),
		field.Int("page").Optional().Nillable(),
		field.Time("inactive_since").Optional().Nillable(),
	}
}

func (RoadmapCitation) Edges() []ent.Edge {
	return []ent.Edge{
		link("roadmap_item", RoadmapItem.Type, "roadmap_item_id"),
		link("passage", GuidelineChunk.Type, "guideline_chunk_id"),
	}
}

func (RoadmapCitation) Indexes() []ent.Index {
	return []ent.Index{index.Fields("roadmap_item_id")}
}

// ExerciseLock stops one exercise of a roadmap until a doctor or a new version lifts it.
type ExerciseLock struct {
	ent.Schema
}

func (ExerciseLock) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("patient_id", uuidType),
		field.UUID("roadmap_item_id", uuidType),
		// Alert: a symptom. The others come from the latest examination: ruled out, too early, or now needing caution.
		field.Enum("reason").Values("alert", "contraindicated", "not_yet", "caution"),
		field.UUID("clinical_record_id", uuidType).Optional().Nillable(),
		field.Bool("is_home_only").Default(false),
		field.Time("locked_at"),
		field.Time("unlocked_at").Optional().Nillable(),
	}
}

func (ExerciseLock) Edges() []ent.Edge {
	return []ent.Edge{
		link("patient", Patient.Type, "patient_id"),
		link("roadmap_item", RoadmapItem.Type, "roadmap_item_id"),
		optionalLink("clinical_record", ClinicalRecord.Type, "clinical_record_id"),
	}
}

func (ExerciseLock) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("roadmap_item_id"),
		index.Fields("roadmap_item_id", "reason").Unique().StorageKey("exercise_locks_one_per_reason").
			Annotations(entsql.IndexWhere("((unlocked_at IS NULL) AND (clinical_record_id IS NOT NULL))")),
	}
}

// TreatmentConsent is what the patient, or whoever decides for them, said about a roadmap version.
type TreatmentConsent struct {
	ent.Schema
}

func (TreatmentConsent) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.UUID("roadmap_version_id", uuidType),
		field.Int64("explained_by"),
		// Clinic: the patient can't decide and has nobody, so someone the clinic trusts with it decides.
		field.Enum("decider_kind").Values("patient", "representative", "temporary_signer", "clinic"),
		// As it was at the time, since a representative may change later.
		field.String("decider_name"),
		field.UUID("representative_id", uuidType).Optional().Nillable(),
		field.Int64("decider_account_id").Optional().Nillable(),
		field.Enum("decision").Values("agreed", "refused", "withdrawn"),
		field.Text("reason").Optional().Nillable(),
		field.Enum("method").Values("paper", "tablet", "otp", "in_app"),
		// The files themselves aren't stored yet, so nothing checks this ID.
		field.UUID("evidence_file_id", uuidType).Optional().Nillable(),
		field.Time("decided_at"),
	}
}

func (TreatmentConsent) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("roadmap_version", RoadmapVersion.Type, "roadmap_version_id"),
		link("explainer", Account.Type, "explained_by"),
		optionalLink("representative", Representative.Type, "representative_id"),
		optionalLink("decider", Account.Type, "decider_account_id"),
	}
}

func (TreatmentConsent) Indexes() []ent.Index {
	return []ent.Index{index.Fields("roadmap_version_id")}
}

type GroupedExercise struct {
	TechniqueID     uuid.UUID   `json:"technique_id"`
	BodyRegion      string      `json:"body_region"`
	Name            string      `json:"name" doc:"With the limb"`
	ProcedureNumber string      `json:"procedure_number"`
	Group           string      `json:"group" enum:"suitable,caution,missing_data,not_yet,locked"`
	Reasons         []string    `json:"reasons"`
	NotStated       []string    `json:"not_stated" doc:"Which of locks and cautions the guideline leaves blank"`
	Prerequisites   []uuid.UUID `json:"prerequisites"`
	Step            int         `json:"step" doc:"Where it comes among the others, from 1"`
	HasOrderBasis   bool        `json:"has_order_basis" doc:"False when the guideline doesn't place it among the others"`
}

type DroppedSuggestion struct {
	Name   string `json:"name"`
	Reason string `json:"reason" enum:"not_offered,repeated,no_citation,too_many"`
}

// RoadmapChange is one exercise a therapist wants changed. The note is free text; the doctor writes the dose.
type RoadmapChange struct {
	Action      string    `json:"action" enum:"add,remove,reduce_dose,change"`
	TechniqueID uuid.UUID `json:"technique_id"`
	BodyRegion  string    `json:"body_region,omitempty"`
	Note        string    `json:"note,omitempty"`
}

// Proposal is a therapist asking the main doctor to change the clinical stage or the approved roadmap.
type Proposal struct {
	ent.Schema
}

func (Proposal) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Int64("therapist_id"),
		field.Int64("doctor_id"),
		field.Enum("kind").Values("clinical_stage", "roadmap_change"),
		field.Enum("target_stage").Values("flaccid", "spastic", "integration").Optional().Nillable(),
		field.JSON("changes", []RoadmapChange{}).Optional(),
		field.UUID("roadmap_version_id", uuidType).Optional().Nillable(),
		// The evidence: a score, a session, or both.
		field.UUID("assessment_id", uuidType).Optional().Nillable(),
		field.UUID("therapy_session_id", uuidType).Optional().Nillable(),
		field.Text("reason"),
		field.Enum("status").Values("pending", "accepted", "rejected").Default("pending"),
		field.Text("decision_reason").Optional().Nillable(),
		field.Time("decided_at").Optional().Nillable(),
		// What accepting it created: a new examination version, or a draft.
		field.UUID("clinical_record_id", uuidType).Optional().Nillable(),
		field.UUID("draft_id", uuidType).Optional().Nillable(),
		field.Int("reminders_sent").Default(0),
		createdAt(),
	}
}

func (Proposal) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("therapist", Account.Type, "therapist_id"),
		link("doctor", Account.Type, "doctor_id"),
		optionalLink("roadmap_version", RoadmapVersion.Type, "roadmap_version_id"),
		optionalLink("assessment", StageAssessment.Type, "assessment_id"),
		optionalLink("therapy_session", TherapySession.Type, "therapy_session_id"),
		optionalLink("clinical_record", ClinicalRecord.Type, "clinical_record_id"),
		optionalLink("draft", RoadmapVersion.Type, "draft_id"),
	}
}

func (Proposal) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("episode_id", "created_at"),
		index.Fields("episode_id", "kind").Unique().StorageKey("proposals_one_pending").
			Annotations(entsql.IndexWhere("((status)::text = 'pending'::text)")),
	}
}
