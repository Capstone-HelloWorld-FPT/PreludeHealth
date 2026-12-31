package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// ExerciseResult is how one exercise went: in a therapy session, or once at home when it names no session.
type ExerciseResult struct {
	ent.Schema
}

func (ExerciseResult) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		field.UUID("roadmap_item_id", uuidType),
		field.UUID("therapy_session_id", uuidType).Optional().Nillable(),
		field.Enum("result").Values("done", "partial", "not_done"),
		field.Text("reason").Optional().Nillable(),
		field.Time("done_on").SchemaType(dateColumn),
		field.Int64("recorded_by"),
		// When the patient did it at home; createdAt is when the server heard of it.
		field.Time("done_at").Optional().Nillable(),
		createdAt(),
	}
}

func (ExerciseResult) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("roadmap_item", RoadmapItem.Type, "roadmap_item_id"),
		optionalLink("therapy_session", TherapySession.Type, "therapy_session_id"),
		link("recorder", Account.Type, "recorded_by"),
	}
}

func (ExerciseResult) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("episode_id", "done_on"),
		index.Fields("therapy_session_id", "roadmap_item_id").Unique(),
	}
}

// Alert is somebody feeling unwell. While one is open, no exercise of the episode may be done.
type Alert struct {
	ent.Schema
}

func (Alert) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("episode_id", uuidType),
		// By the clinic's table of signs, from the symptoms. Another report about the same episode only ever raises it.
		// A note is only recorded: it is stored closed, by nobody.
		field.Enum("level").Values("urgent", "attention", "note"),
		field.JSON("symptoms", []string{}),
		field.Text("note").Optional().Nillable(),
		field.Int64("reported_by"),
		// The last report, which an examination has to come after.
		field.Time("reported_at"),
		createdAt(),
		// When those who see every roadmap heard that it is still open after the clinic's limit.
		field.Time("escalated_at").Optional().Nillable(),
		field.Bool("is_false_alarm").Default(false),
		field.Text("outcome").Optional().Nillable(),
		field.Int64("closed_by").Optional().Nillable(),
		field.Time("closed_at").Optional().Nillable(),
		field.Enum("source").Values("app", "chatbot").Default("app"),
	}
}

func (Alert) Edges() []ent.Edge {
	return []ent.Edge{
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("reporter", Account.Type, "reported_by"),
		optionalLink("closer", Account.Type, "closed_by"),
	}
}

func (Alert) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("episode_id").Unique().StorageKey("alerts_one_open").
			Annotations(entsql.IndexWhere("(closed_at IS NULL)")),
	}
}

// Upload is a file somebody attached as evidence, such as a signed consent. The content is in the private bucket.
type Upload struct {
	ent.Schema
}

func (Upload) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.Enum("kind").Values("treatment_consent", "delegation_document", "discharge_paper", "representative_paper",
			"identity_paper", "advance_wish"),
		field.String("content_type").MaxLen(50),
		field.Int64("size_bytes").Positive(),
		field.Int64("uploaded_by"),
		createdAt(),
	}
}

func (Upload) Edges() []ent.Edge {
	return []ent.Edge{edge.To("uploader", Account.Type).Field("uploaded_by").Unique().Required().
		Annotations(entsql.OnDelete(entsql.NoAction))}
}

// TherapySessionRevision is what a session's record said before somebody corrected it. It is never changed.
type TherapySessionRevision struct {
	ent.Schema
}

// RecordedResult is one exercise as a replaced record had it.
type RecordedResult struct {
	ItemID uuid.UUID `json:"item_id"`
	Result string    `json:"result"`
	Reason *string   `json:"reason,omitempty"`
}

func (TherapySessionRevision) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("therapy_session_id", uuidType),
		field.Int("number").Positive(),
		field.Int("systolic").Optional().Nillable(),
		field.Int("diastolic").Optional().Nillable(),
		field.Int("pulse").Optional().Nillable(),
		field.Text("note").Optional().Nillable(),
		field.JSON("results", []RecordedResult{}),
		field.Int64("recorded_by"),
		field.Time("recorded_at"),
		field.Int64("replaced_by"),
		field.Time("replaced_at"),
		field.Text("replace_reason"),
	}
}

func (TherapySessionRevision) Edges() []ent.Edge {
	return []ent.Edge{
		link("therapy_session", TherapySession.Type, "therapy_session_id"),
		link("recorder", Account.Type, "recorded_by"),
		link("replacer", Account.Type, "replaced_by"),
	}
}

func (TherapySessionRevision) Indexes() []ent.Index {
	return []ent.Index{index.Fields("therapy_session_id", "number").Unique()}
}
