use laravel::db::AnyTransaction;

// Chunks are what search reads. They are derived from a revision's sections when it is approved and
// never edited by hand: a mistake is corrected in its block, and the chunks are made again.
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().ensure_vector_extension().await?;

    tx.schema()
        .alter("guideline_revisions", |table| {
            table
                .foreign_id("approved_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamp("approved_at").nullable();
            // Set while a queued job prepares the revision for search...
            table.timestamp("publish_requested_at").nullable();
            table.string("publish_error").nullable();
        })
        .await?;

    tx.schema()
        .create("guideline_chunks", |table| {
            table.id();
            table
                .foreign_id("revision_id")
                .references("guideline_revisions")
                .cascade_on_delete();
            table.foreign_id("section_id");
            table.integer("position");
            // The headings above the text, joined: "Bại não > II. Chẩn đoán > 1. Lâm sàng"...
            table.text("heading");
            table.text("content");
            table.integer("first_page");
            table.integer("last_page");
            // No index on purpose: a few thousand chunks are compared exactly in milliseconds, and an
            // approximate index would lose matches once filtered to the guidelines in force.
            table.vector("embedding", 1024).nullable();
            table.string("embedding_model").nullable();

            table
                .foreign(["section_id", "revision_id"])
                .references("guideline_sections", ["id", "revision_id"])
                .cascade_on_delete();
            table.unique(["revision_id", "position"]);
            table.index(["section_id"]);
        })
        .await?;

    for statement in [
        "ALTER TABLE guideline_chunks ADD COLUMN search tsvector NOT NULL \
         GENERATED ALWAYS AS (to_tsvector('simple', heading || ' ' || content)) STORED",
        "CREATE INDEX guideline_chunks_search_index ON guideline_chunks USING gin (search)",
        "ALTER TABLE guideline_chunks ADD CONSTRAINT guideline_chunks_content_rule \
         CHECK (btrim(content) <> '' AND first_page >= 1 AND last_page >= first_page)",
        "ALTER TABLE guideline_chunks ADD CONSTRAINT guideline_chunks_embedding_rule \
         CHECK ((embedding IS NULL) = (embedding_model IS NULL))",
    ] {
        tx.query(statement).statement().await?;
    }

    Ok(())
}
