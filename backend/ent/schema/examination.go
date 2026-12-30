package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// ClinicalRecord is one version of an episode's examination. A change is a new row.
type ClinicalRecord struct {
	ent.Schema
}

func (ClinicalRecord) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Int("version_no").Positive(),
		field.UUID("visit_id", uuidType).Optional().Nillable(),
		field.Text("diagnosis"),
		field.Bool("is_stroke").Default(false),
		field.Enum("stroke_type").Values("ischemic", "hemorrhagic", "unknown").Optional().Nillable(),
		field.Enum("affected_side").Values("left", "right", "bilateral").Optional().Nillable(),
		field.Time("onset_at").Optional().Nillable(),
		field.Bool("onset_estimated").Default(false),
		field.Bool("onset_hour_unknown").Default(false),
		field.Bool("is_new_stroke_suspected").Default(false),
		field.Text("medical_history").Optional().Nillable(),
		// Nil until a doctor decided whether outpatient treatment is safe.
		field.Bool("is_outpatient_fit").Optional().Nillable(),
		field.Text("outpatient_fit_reason").Optional().Nillable(),
		field.JSON("comorbidities", []string{}).Default([]string{}),
		field.JSON("current_medicines", []string{}).Default([]string{}),
		field.UUID("discharge_paper_file_id", uuidType).Optional().Nillable(),
		field.String("discharge_paper_issuer").Optional().Nillable(),
		field.Time("discharge_paper_date").SchemaType(dateColumn).Optional().Nillable(),
		field.Text("discharge_paper_missing_reason").Optional().Nillable(),
		field.Int64("created_by"),
		field.Time("recorded_at").Default(time.Now),
		field.Bool("is_view_tracked").Default(false),
	}
}

func (ClinicalRecord) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		optionalLink("visit", Visit.Type, "visit_id"),
		link("creator", Account.Type, "created_by"),
	}
}

func (ClinicalRecord) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id", "version_no").Unique()}
}

// ClinicalFinding is a physical condition or contraindication found in an examination.
type ClinicalFinding struct {
	ent.Schema
}

func (ClinicalFinding) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("clinical_record_id", uuidType),
		field.String("factor_code").MaxLen(50),
		field.String("body_region").Optional().Nillable().MaxLen(50),
		field.String("value"),
		field.Int("grade").Optional().Nillable(),
		field.Time("examined_on").SchemaType(dateColumn),
	}
}

func (ClinicalFinding) Edges() []ent.Edge {
	return []ent.Edge{link("clinical_record", ClinicalRecord.Type, "clinical_record_id")}
}

func (ClinicalFinding) Indexes() []ent.Index {
	return []ent.Index{index.Fields("clinical_record_id")}
}

type TreatmentGoal struct {
	ID       uuid.UUID `json:"id"`
	Activity string    `json:"activity"`
	Measure  string    `json:"measure"`
	ReviewOn string    `json:"review_on" format:"date"`
}

type TreatmentGoals struct {
	ent.Schema
}

func (TreatmentGoals) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.Int("version_no").Positive(),
		field.Enum("status").Values("proposed", "confirmed"),
		field.Text("patient_wish"),
		field.JSON("goals", []TreatmentGoal{}),
		field.Int64("created_by"),
		field.Time("recorded_at").Default(time.Now),
	}
}

func (TreatmentGoals) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("creator", Account.Type, "created_by"),
	}
}

func (TreatmentGoals) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id", "version_no").Unique()}
}

// StageAssessment scores and stages a patient. Each one is a new row, so the history of stages stays intact.
type StageAssessment struct {
	ent.Schema
}

func (StageAssessment) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.UUID("clinical_record_id", uuidType).Optional().Nillable(),
		// The order a therapist scored the patient for.
		field.UUID("order_id", uuidType).Optional().Nillable(),
		field.Int("nihss").Optional().Nillable(),
		field.Int("mrs").Optional().Nillable(),
		field.Int("barthel").Optional().Nillable(),
		field.Int("fim").Optional().Nillable(),
		// How long ago the stroke began: under 24 hours, up to 3 months, up to 6 months, or longer.
		field.Enum("time_stage").Values("hyperacute", "early_recovery", "late_recovery", "chronic").Optional().Nillable(),
		// Counted from the onset, or set by a doctor with a reason.
		field.Enum("time_stage_source").Values("auto", "override").Optional().Nillable(),
		field.Text("override_reason").Optional().Nillable(),
		field.Enum("proposed_time_stage").Values("early_recovery", "late_recovery", "chronic").Optional().Nillable(),
		field.Text("proposed_time_stage_reason").Optional().Nillable(),
		field.Enum("time_stage_status").Values("proposed", "confirmed", "rejected").Optional().Nillable(),
		field.Int64("time_stage_proposed_by").Optional().Nillable(),
		field.Int64("time_stage_decided_by").Optional().Nillable(),
		field.Text("time_stage_decision_note").Optional().Nillable(),
		field.Enum("clinical_stage").Values("flaccid", "spastic", "integration").Optional().Nillable(),
		// A covering doctor's stage is only proposed: nothing changes until the main doctor confirms it.
		field.Enum("clinical_stage_status").Values("proposed", "confirmed", "rejected").Optional().Nillable(),
		field.Text("clinical_stage_note").Optional().Nillable(),
		field.Int64("confirmed_by").Optional().Nillable(),
		field.Int64("created_by"),
		field.Time("recorded_at").Default(time.Now),
	}
}

func (StageAssessment) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		optionalLink("clinical_record", ClinicalRecord.Type, "clinical_record_id"),
		optionalLink("order", TherapyOrder.Type, "order_id"),
		optionalLink("confirmer", Account.Type, "confirmed_by"),
		optionalLink("time_stage_proposer", Account.Type, "time_stage_proposed_by"),
		optionalLink("time_stage_decider", Account.Type, "time_stage_decided_by"),
		link("creator", Account.Type, "created_by"),
	}
}

func (StageAssessment) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id", "recorded_at"), index.Fields("clinical_record_id")}
}

type ExaminationView struct {
	ent.Schema
}

func (ExaminationView) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Int64("account_id"),
		field.UUID("clinical_record_id", uuidType),
		createdAt(),
	}
}

func (ExaminationView) Edges() []ent.Edge {
	return []ent.Edge{
		link("account", Account.Type, "account_id"),
		link("clinical_record", ClinicalRecord.Type, "clinical_record_id"),
	}
}

func (ExaminationView) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account_id", "clinical_record_id").Unique()}
}
