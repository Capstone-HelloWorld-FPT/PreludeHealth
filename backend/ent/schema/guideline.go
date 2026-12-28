package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Guideline is a Bộ Y tế decree and the guideline it issues, whichever PDFs it circulates as.
type Guideline struct {
	ent.Schema
}

var dateColumn = map[string]string{dialect.Postgres: "date"}

func (Guideline) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		// Always in the form guidelines.NormalizeNumber returns.
		field.String("document_number").NotEmpty().MaxLen(50),
		field.String("title").NotEmpty().MaxLen(500),
		field.Enum("kind").Values("treatment", "procedure"),
		field.Time("issued_on").SchemaType(dateColumn),
		// Bộ Y tế restarts its numbering every year, so a number names one decree within its year.
		field.Int("issued_year"),
		field.Time("effective_on").SchemaType(dateColumn),
		field.Int64("created_by").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Guideline) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("relations", GuidelineRelation.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("replaced_or_amended_by", GuidelineRelation.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
		edge.To("files", GuidelineFile.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
		edge.To("revisions", GuidelineRevision.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
		edge.From("creator", Account.Type).Ref("created_guidelines").Field("created_by").Unique(),
	}
}

func (Guideline) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("document_number", "issued_year").Unique(),
	}
}

// GuidelineRelation says that a guideline replaces or amends another. The target needs no file: a decree nobody will
// import still has to be known as replaced.
type GuidelineRelation struct {
	ent.Schema
}

func (GuidelineRelation) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("guideline_id"),
		field.Int64("target_id"),
		field.Enum("kind").Values("replaces", "amends"),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (GuidelineRelation) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("guideline", Guideline.Type).Ref("relations").Field("guideline_id").Unique().Required(),
		edge.From("target", Guideline.Type).Ref("replaced_or_amended_by").Field("target_id").Unique().Required(),
	}
}

func (GuidelineRelation) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("guideline_id", "target_id").Unique(),
		index.Fields("target_id"),
	}
}

// GuidelineFile is one PDF of a guideline, stored in the private bucket under its hash.
type GuidelineFile struct {
	ent.Schema
}

func (GuidelineFile) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("guideline_id"),
		field.String("sha256").Unique().MinLen(64).MaxLen(64),
		field.String("original_name").MaxLen(255),
		field.Int64("size_bytes").Positive(),
		field.Int("page_count").Positive(),
		field.Int64("uploaded_by").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (GuidelineFile) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("guideline", Guideline.Type).Ref("files").Field("guideline_id").Unique().Required(),
		edge.To("revisions", GuidelineRevision.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
		edge.From("uploader", Account.Type).Ref("uploaded_guideline_files").Field("uploaded_by").Unique(),
	}
}

func (GuidelineFile) Indexes() []ent.Index {
	return []ent.Index{index.Fields("guideline_id")}
}

// GuidelineRevision is one extraction of a file, and the review of what it found.
type GuidelineRevision struct {
	ent.Schema
}

func (GuidelineRevision) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("guideline_id"),
		field.Int64("guideline_file_id"),
		field.Int("number").Positive(),
		field.Enum("status").
			Values("draft", "in_review", "approved", "published", "archived", "discarded").Default("draft"),
		// Sent by the Studio, so that retrying an import finds the revision it already made.
		field.UUID("import_key", uuidType).Unique().Immutable(),
		field.String("engine").MaxLen(50),
		field.String("engine_version").Optional().Nillable().MaxLen(50),
		// Pages left blank on purpose, such as separators.
		field.JSON("blank_pages", []int{}).Default([]int{}),
		field.Int64("created_by").Optional().Nillable(),
		field.Int64("submitted_by").Optional().Nillable(),
		field.Time("submitted_at").Optional().Nillable(),
		field.Text("review_note").Optional().Nillable(),
		field.Int64("review_requested_by").Optional().Nillable(),
		field.Time("review_requested_at").Optional().Nillable(),
		field.Int64("approved_by").Optional().Nillable(),
		field.Time("approved_at").Optional().Nillable(),
		// Set while the revision is being prepared for search, in the background.
		field.Time("publish_requested_at").Optional().Nillable(),
		field.String("publish_error").Optional().Nillable(),
		field.Int64("published_by").Optional().Nillable(),
		field.Time("published_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (GuidelineRevision) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("guideline", Guideline.Type).Ref("revisions").Field("guideline_id").Unique().Required(),
		edge.From("file", GuidelineFile.Type).Ref("revisions").Field("guideline_file_id").Unique().Required(),
		edge.To("blocks", GuidelineBlock.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("chunks", GuidelineChunk.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("page_claims", GuidelinePageClaim.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("creator", Account.Type).Field("created_by").Unique(),
		edge.To("submitter", Account.Type).Field("submitted_by").Unique(),
		edge.To("review_requester", Account.Type).Field("review_requested_by").Unique(),
		edge.To("approver", Account.Type).Field("approved_by").Unique(),
		edge.To("publisher", Account.Type).Field("published_by").Unique(),
	}
}

func (GuidelineRevision) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("guideline_id", "number").Unique(),
		// Two admins can't review competing drafts of one guideline, and search only ever sees one version of it. The
		// conditions are spelled the way PostgreSQL stores them, or every new migration would create them again.
		index.Fields("guideline_id").Unique().StorageKey("guideline_revisions_one_open").
			Annotations(entsql.IndexWhere("(((status)::text = 'draft'::text) OR ((status)::text = 'in_review'::text) OR ((status)::text = 'approved'::text))")),
		index.Fields("guideline_id").Unique().StorageKey("guideline_revisions_one_published").
			Annotations(entsql.IndexWhere("((status)::text = 'published'::text)")),
	}
}

// GuidelineBlock is a paragraph, table or image as laid out on the page. The Studio picks the ID, so sending a block
// twice can't create it twice.
type GuidelineBlock struct {
	ent.Schema
}

func (GuidelineBlock) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuidType).Immutable(),
		field.Int64("revision_id"),
		field.Int("page").Positive(),
		field.Int("position").NonNegative(),
		field.Enum("kind").Values("title", "text", "list", "table", "image", "equation", "index"),
		// [x1, y1, x2, y2], as fractions of the page.
		field.JSON("bbox", [4]float64{}),
		// What the extractor read. Never changes.
		field.Text("raw_markdown").Immutable(),
		field.Text("markdown"),
		field.Enum("status").Values("pending", "approved", "excluded").Default("pending"),
		// Nil lets the outline decide; true joins the block to the one before it, false keeps them apart.
		field.Bool("continues_previous").Optional().Nillable(),
		// Grows by one with every change; a write based on an older version is refused.
		field.Int("lock_version").Positive().Default(1),
		field.Int64("edited_by").Optional().Nillable(),
		field.Int64("reviewed_by").Optional().Nillable(),
		field.Time("reviewed_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (GuidelineBlock) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("revision", GuidelineRevision.Type).Ref("blocks").Field("revision_id").Unique().Required(),
		edge.To("edits", GuidelineBlockEdit.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.To("editor", Account.Type).Field("edited_by").Unique(),
		edge.To("reviewer", Account.Type).Field("reviewed_by").Unique(),
	}
}

func (GuidelineBlock) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("revision_id", "page", "position").Unique(),
	}
}

// GuidelineBlockEdit is one change to a block, and who made it.
type GuidelineBlockEdit struct {
	ent.Schema
}

func (GuidelineBlockEdit) Fields() []ent.Field {
	status := func(name string) ent.Field {
		return field.Enum(name).Values("pending", "approved", "excluded").Immutable()
	}
	return []ent.Field{
		field.Int64("id").Positive(),
		field.UUID("block_id", uuidType).Immutable(),
		field.Int64("actor_id").Optional().Nillable(),
		// The block's version this edit produced.
		field.Int("lock_version").Positive().Immutable(),
		field.Text("markdown_before").Immutable(),
		field.Text("markdown_after").Immutable(),
		status("status_before"),
		status("status_after"),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (GuidelineBlockEdit) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("block", GuidelineBlock.Type).Ref("edits").Field("block_id").Unique().Required().Immutable(),
		edge.To("actor", Account.Type).Field("actor_id").Unique(),
	}
}

func (GuidelineBlockEdit) Indexes() []ent.Index {
	return []ent.Index{index.Fields("block_id", "lock_version").Unique()}
}

// GuidelinePageClaim tells others who is working on which pages of a draft. It stops nobody: lock_version does that.
type GuidelinePageClaim struct {
	ent.Schema
}

func (GuidelinePageClaim) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("id").Positive(),
		field.Int64("revision_id"),
		field.Int64("account_id"),
		field.Int("first_page").Positive(),
		field.Int("last_page").Positive(),
		field.Time("expires_at"),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (GuidelinePageClaim) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("revision", GuidelineRevision.Type).Ref("page_claims").Field("revision_id").Unique().Required(),
		edge.To("account", Account.Type).Field("account_id").Unique().Required().
			Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

func (GuidelinePageClaim) Indexes() []ent.Index {
	return []ent.Index{index.Fields("revision_id", "account_id").Unique()}
}

// Checks every row must pass, whichever client wrote it.
func checks(rules map[string]string) []schema.Annotation {
	return []schema.Annotation{entsql.Checks(rules)}
}

func (Guideline) Annotations() []schema.Annotation {
	return checks(map[string]string{
		// Nghị định 30/2020/NĐ-CP, appendix I: number, slash, type and issuer; below 10 with a zero.
		"guidelines_number_rule":    `document_number ~ '^(0[1-9]|[1-9][0-9]+)/QĐ-BYT$'`,
		"guidelines_year_rule":      `issued_year = date_part('year', issued_on)`,
		"guidelines_effective_rule": `effective_on >= issued_on`,
		"guidelines_title_rule":     `title IS NFC NORMALIZED AND title !~ '[ƣƢ]'`,
	})
}

func (GuidelineRelation) Annotations() []schema.Annotation {
	return checks(map[string]string{"guideline_relations_target_rule": `target_id <> guideline_id`})
}

func (GuidelineRevision) Annotations() []schema.Annotation {
	return checks(map[string]string{
		"guideline_revisions_submitted_rule": `status <> 'in_review' OR submitted_at IS NOT NULL`,
		"guideline_revisions_published_rule": `status <> 'published' OR published_at IS NOT NULL`,
	})
}

func (GuidelineBlock) Annotations() []schema.Annotation {
	return checks(map[string]string{
		// Search and hashes compare code points: one spelling of "ư" and of every accent. The raw text keeps whatever
		// the PDF held.
		"guideline_blocks_text_rule":     `markdown IS NFC NORMALIZED AND markdown !~ '[ƣƢ]'`,
		"guideline_blocks_approved_rule": `status <> 'approved' OR (reviewed_at IS NOT NULL AND btrim(markdown) <> '')`,
	})
}

func (GuidelinePageClaim) Annotations() []schema.Annotation {
	return checks(map[string]string{"guideline_page_claims_pages_rule": `last_page >= first_page`})
}
