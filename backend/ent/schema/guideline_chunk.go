package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// GuidelineChunk is a passage that search can find. Chunks are made from a revision's blocks when it is approved and
// never edited: a mistake is corrected in its block, and the chunks are made again.
type GuidelineChunk struct {
	ent.Schema
}

func (GuidelineChunk) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id"),
		field.Int64("revision_id").Immutable(),
		field.Int("position").NonNegative().Immutable(),
		field.Text("heading").Immutable(),
		field.Text("content").Immutable(),
		field.Int("first_page").Positive().Immutable(),
		field.Int("last_page").Positive().Immutable(),
		field.JSON("source_block_ids", []uuid.UUID{}).Immutable(),
		// Not indexed: a few thousand vectors are compared exactly in milliseconds, and an approximate index would lose
		// matches once filtered to the guidelines in force.
		field.Other("embedding", pgvector.Vector{}).
			SchemaType(map[string]string{dialect.Postgres: "vector(1024)"}).
			Optional().Nillable(),
		// Vectors of two models can't be compared.
		field.String("embedding_model").Optional().Nillable(),
		// Filled by a trigger, from the heading and the content.
		field.String("search").SchemaType(map[string]string{dialect.Postgres: "tsvector"}).Optional().Immutable(),
	}
}

func (GuidelineChunk) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("revision", GuidelineRevision.Type).Ref("chunks").Field("revision_id").Unique().Required().Immutable(),
	}
}

func (GuidelineChunk) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("revision_id", "position").Unique(),
		index.Fields("search").Annotations(entsql.IndexType("GIN")),
	}
}

func (GuidelineChunk) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Checks(map[string]string{
			"guideline_chunks_embedding_rule": "(embedding IS NULL) = (embedding_model IS NULL)",
			"guideline_chunks_pages_rule":     "last_page >= first_page",
		}),
	}
}
