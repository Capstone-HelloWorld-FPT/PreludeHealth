package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Document is a guideline's PDF uploaded on the web, stored in the private bucket under its hash, and how far reading it
// has come.
type Document struct {
	ent.Schema
}

func (Document) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.String("sha256").Unique().Immutable().MinLen(64).MaxLen(64),
		field.String("original_name").MaxLen(255),
		field.Int64("size_bytes").Positive(),
		field.Int("page_count").Positive(),
		// What the PDF says about itself, which may be nothing.
		field.Text("pdf_title").Default(""),
		field.Text("pdf_author").Default(""),
		field.Text("pdf_creator").Default(""),
		field.Time("pdf_created_at").Optional().Nillable(),
		field.Enum("status").Values("uploaded", "processing", "ready", "failed").Default("uploaded"),
		// The pages that were last asked for.
		field.Int("from_page").Optional().Nillable().Positive(),
		field.Int("to_page").Optional().Nillable().Positive(),
		// The model's batches that are still to be collected. Empty while processing: the pages haven't been sent yet.
		field.Strings("batch_ids").Optional(),
		field.String("error").Optional().Nillable(),
		field.Int64("uploaded_by").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Document) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("pages", DocumentPage.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("uploader", Account.Type).Field("uploaded_by").Unique().Annotations(entsql.OnDelete(entsql.SetNull)),
	}
}

func (Document) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status")}
}

// DocumentPage is one page of a document as Markdown.
type DocumentPage struct {
	ent.Schema
}

func (DocumentPage) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("document_id"),
		field.Int("page").Positive(),
		field.Text("markdown"),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (DocumentPage) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("document", Document.Type).Ref("pages").Field("document_id").Unique().Required(),
	}
}

func (DocumentPage) Indexes() []ent.Index {
	return []ent.Index{index.Fields("document_id", "page").Unique()}
}
