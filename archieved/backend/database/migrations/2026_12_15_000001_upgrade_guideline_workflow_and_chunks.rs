use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    upgrade_revisions(tx).await?;
    upgrade_blocks_and_chunks(tx).await?;
    create_page_claims(tx).await
}

async fn upgrade_revisions(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    // Expand `guideline_revisions.status` to include `in_review`, regardless of the generated check name.
    tx.query(
        "DO $$ \
         DECLARE r RECORD; \
         BEGIN \
             FOR r IN \
                 SELECT conname FROM pg_constraint \
                 WHERE conrelid = 'guideline_revisions'::regclass \
                   AND contype = 'c' \
                   AND pg_get_constraintdef(oid) LIKE '%status%' \
                   AND pg_get_constraintdef(oid) LIKE '%draft%' \
             LOOP \
                 EXECUTE format('ALTER TABLE guideline_revisions DROP CONSTRAINT %I', r.conname); \
             END LOOP; \
         END $$;",
    )
    .statement()
    .await?;

    tx.query(
        "ALTER TABLE guideline_revisions ADD CONSTRAINT guideline_revisions_status_check \
         CHECK (status IN ('draft', 'in_review', 'approved', 'published', 'archived', 'discarded'))",
    )
    .statement()
    .await?;

    tx.query("DROP INDEX IF EXISTS guideline_revisions_one_open")
        .statement()
        .await?;
    tx.query(
        "CREATE UNIQUE INDEX guideline_revisions_one_open \
         ON guideline_revisions (guideline_id) WHERE status IN ('draft', 'in_review', 'approved')",
    )
    .statement()
    .await?;

    tx.schema()
        .alter("guideline_revisions", |table| {
            table
                .foreign_id("submitted_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamp("submitted_at").nullable();
            table.text("review_note").nullable();
            table
                .foreign_id("review_requested_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamp("review_requested_at").nullable();
        })
        .await
}

async fn upgrade_blocks_and_chunks(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    for statement in [
        "ALTER TABLE guideline_revisions ADD COLUMN blank_pages JSONB NOT NULL DEFAULT '[]'::jsonb",
        "ALTER TABLE guideline_revisions ADD CONSTRAINT guideline_revisions_submitted_rule \
         CHECK (status <> 'in_review' OR submitted_at IS NOT NULL)",
        "ALTER TABLE guideline_blocks ADD COLUMN continues_previous BOOLEAN NULL DEFAULT NULL",
        "ALTER TABLE guideline_chunks ADD COLUMN source_block_ids JSONB NOT NULL DEFAULT '[]'::jsonb",
        "ALTER TABLE guideline_sections DROP CONSTRAINT IF EXISTS guideline_sections_level_rule",
        "ALTER TABLE guideline_sections ADD CONSTRAINT guideline_sections_level_rule \
         CHECK ((kind = 'section') = (parent_id IS NOT NULL) OR kind = 'references')",
    ] {
        tx.query(statement).statement().await?;
    }
    Ok(())
}

async fn create_page_claims(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    // Soft page-range claims for multi-editor Shared Workspace coordination on a draft revision.
    tx.schema()
        .create("guideline_page_claims", |table| {
            table.id();
            table
                .foreign_id("revision_id")
                .references("guideline_revisions")
                .cascade_on_delete();
            table.foreign_id("user_id").references("accounts").cascade_on_delete();
            table.integer("first_page");
            table.integer("last_page");
            table.timestamp("expires_at");
            table.timestamps();

            table.unique(["revision_id", "user_id"]);
            table.index(["revision_id", "expires_at"]);
        })
        .await?;

    tx.query(
        "ALTER TABLE guideline_page_claims ADD CONSTRAINT guideline_page_claims_pages_rule \
         CHECK (first_page >= 1 AND last_page >= first_page)",
    )
    .statement()
    .await?;

    Ok(())
}
