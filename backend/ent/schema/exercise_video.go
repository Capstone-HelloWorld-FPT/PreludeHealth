package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ExerciseVideo is the recording sent with one answer to an exercise. The file is in the private bucket.
type ExerciseVideo struct {
	ent.Schema
}

func (ExerciseVideo) Fields() []ent.Field {
	return []ent.Field{
		recordID(),
		field.UUID("exercise_result_id", uuidType).Unique(),
		field.UUID("episode_id", uuidType),
		field.String("content_type").MaxLen(40),
		field.Int64("size_bytes"),
		field.Int("seconds"),
		field.Int64("uploaded_by"),
		createdAt(),
	}
}

func (ExerciseVideo) Edges() []ent.Edge {
	return []ent.Edge{
		link("exercise_result", ExerciseResult.Type, "exercise_result_id"),
		link("episode", TreatmentEpisode.Type, "episode_id"),
		link("uploader", Account.Type, "uploaded_by"),
	}
}

func (ExerciseVideo) Indexes() []ent.Index {
	return []ent.Index{index.Fields("episode_id"), index.Fields("exercise_result_id").Unique()}
}
