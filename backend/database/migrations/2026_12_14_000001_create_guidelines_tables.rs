use laravel::db::AnyTransaction;
use laravel::db::sqlx::AssertSqlSafe;

const SECTION_ROLES: [&str; 11] = [
    "overview",
    "diagnosis",
    "treatment",
    "follow_up",
    "indications",
    "contraindications",
    "precautions",
    "preparation",
    "steps",
    "monitoring",
    "complications",
];

// guideline (the decree) → files (its PDFs) → revisions (one extraction and its review)
// → sections (the heading tree) → blocks. Sections are what reviewers work on; search chunks will
// be derived from them, so they are not stored here.
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    create_guidelines(tx).await?;
    create_guideline_relations(tx).await?;
    create_guideline_files(tx).await?;
    create_guideline_revisions(tx).await?;
    create_guideline_sections(tx).await?;
    create_guideline_blocks(tx).await?;
    create_guideline_block_edits(tx).await?;
    add_checks(tx).await
}

async fn create_guidelines(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guidelines", |table| {
            table.id();
            table.string("document_number");
            table.string("title").length(500);
            table.date("issued_on");
            table.date("effective_on");
            table.enumeration("kind", ["treatment", "procedure"]);
            table
                .foreign_id("created_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamps();
        })
        .await?;

    // Bộ Y tế restarts its numbering every year: 54/QĐ-BYT alone names one decree per year...
    tx.query(
        "CREATE UNIQUE INDEX guidelines_number_year_unique \
         ON guidelines (document_number, (extract(year FROM issued_on)))",
    )
    .statement()
    .await?;

    Ok(())
}

// One decree often replaces several, and a guideline in volumes replaces them once per volume...
async fn create_guideline_relations(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guideline_relations", |table| {
            table.id();
            table.foreign_id("guideline_id").constrained().cascade_on_delete();
            table
                .foreign_id("target_id")
                .references("guidelines")
                .restrict_on_delete();
            table.enumeration("kind", ["replaces", "amends"]);
            table.timestamps();

            table.unique(["guideline_id", "target_id"]);
            table.index(["target_id"]);
        })
        .await
}

async fn create_guideline_files(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guideline_files", |table| {
            table.id();
            table.foreign_id("guideline_id").constrained().restrict_on_delete();
            table.char("sha256").length(64).unique();
            table.string("original_name");
            table.big_integer("size_bytes");
            table.integer("page_count");
            table
                .foreign_id("uploaded_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamps();

            // Lets revisions reference a file together with its guideline...
            table.unique(["id", "guideline_id"]);
            table.index(["guideline_id"]);
        })
        .await
}

async fn create_guideline_revisions(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guideline_revisions", |table| {
            table.id();
            table.foreign_id("guideline_id").constrained().restrict_on_delete();
            table.foreign_id("guideline_file_id");
            table.integer("number");
            table
                .enumeration("status", ["draft", "approved", "published", "archived", "discarded"])
                .default("draft");
            // Sent by the Studio, so that retrying an import finds the revision it already made...
            table.uuid("import_key").unique();
            table.string("engine");
            table.string("engine_version").nullable();
            table
                .foreign_id("created_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table
                .foreign_id("published_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamp("published_at").nullable();
            table.timestamps();

            table
                .foreign(["guideline_file_id", "guideline_id"])
                .references("guideline_files", ["id", "guideline_id"])
                .restrict_on_delete();
            table.unique(["guideline_id", "number"]);
        })
        .await?;

    // Two admins can't review competing drafts of one guideline, and search only ever sees one
    // version of it...
    tx.query(
        "CREATE UNIQUE INDEX guideline_revisions_one_open \
         ON guideline_revisions (guideline_id) WHERE status IN ('draft', 'approved')",
    )
    .statement()
    .await?;
    tx.query(
        "CREATE UNIQUE INDEX guideline_revisions_one_published \
         ON guideline_revisions (guideline_id) WHERE status = 'published'",
    )
    .statement()
    .await?;

    Ok(())
}

async fn create_guideline_sections(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guideline_sections", |table| {
            table.id();
            table
                .foreign_id("revision_id")
                .references("guideline_revisions")
                .cascade_on_delete();
            table.foreign_id("parent_id").nullable();
            table.integer("position");
            table.enumeration("kind", ["front_matter", "article", "section", "references", "appendix"]);
            table.enumeration("role", SECTION_ROLES).nullable();
            // As printed: "III", "5.7", "b"...
            table.string("number").length(20).nullable();
            table.text("title");
            table.integer("first_page");
            table.integer("last_page");
            table
                .foreign_id("claimed_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamp("claim_expires_at").nullable();
            table.timestamps();

            table.unique(["id", "revision_id"]);
        })
        .await?;

    // Its own statement: the unique index it points at has to exist first...
    tx.schema()
        .alter("guideline_sections", |table| {
            table
                .foreign(["parent_id", "revision_id"])
                .references("guideline_sections", ["id", "revision_id"])
                .cascade_on_delete();
        })
        .await?;

    // Top-level sections have no parent, and plain unique indexes let NULLs repeat...
    tx.query(
        "CREATE UNIQUE INDEX guideline_sections_order_unique \
         ON guideline_sections (revision_id, parent_id, position) NULLS NOT DISTINCT",
    )
    .statement()
    .await?;

    Ok(())
}

async fn create_guideline_blocks(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guideline_blocks", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("revision_id")
                .references("guideline_revisions")
                .cascade_on_delete();
            // Empty until the revision's headings are turned into sections...
            table.foreign_id("section_id").nullable();
            table.integer("page");
            table.integer("position");
            table.enumeration("kind", ["title", "text", "list", "table", "image", "equation", "index"]);
            table.jsonb("bbox");
            table.text("raw_markdown");
            table.text("markdown");
            table
                .enumeration("status", ["pending", "approved", "excluded"])
                .default("pending");
            table.integer("lock_version").default(1);
            table
                .foreign_id("edited_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table
                .foreign_id("reviewed_by")
                .nullable()
                .references("accounts")
                .null_on_delete();
            table.timestamp("reviewed_at").nullable();
            table.timestamps();

            table
                .foreign(["section_id", "revision_id"])
                .references("guideline_sections", ["id", "revision_id"])
                .no_action_on_delete();
            table.unique(["revision_id", "page", "position"]);
            table.index(["section_id"]);
        })
        .await
}

async fn create_guideline_block_edits(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("guideline_block_edits", |table| {
            table.id();
            table
                .foreign_uuid("block_id")
                .references("guideline_blocks")
                .cascade_on_delete();
            table
                .foreign_id("actor_id")
                .nullable()
                .references("accounts")
                .null_on_delete();
            // The block's version this edit produced...
            table.integer("lock_version");
            table.text("markdown_before");
            table.text("markdown_after");
            table.string("status_before");
            table.string("status_after");
            table.timestamp("created_at").use_current();

            table.unique(["block_id", "lock_version"]);
        })
        .await
}

// Rules of form every row must meet, whichever client wrote it. What a source may really lack, such
// as a section the outline asks for, is for reviewers to judge and isn't checked here.
async fn add_checks(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    for (table, name, rule) in [
        // Nghị định 30/2020/NĐ-CP, appendix I: number, slash, type and issuer; below 10 with a zero.
        ("guidelines", "number", "document_number ~ '^(0[1-9]|[1-9][0-9]+)/QĐ-BYT$'"),
        ("guidelines", "effective", "effective_on >= issued_on"),
        ("guidelines", "title", "title IS NFC NORMALIZED AND title !~ '[ƣƢ]'"),
        ("guideline_relations", "target", "target_id <> guideline_id"),
        ("guideline_files", "sha256", "sha256 ~ '^[0-9a-f]{64}$'"),
        ("guideline_files", "size", "size_bytes > 0 AND page_count > 0"),
        (
            "guideline_revisions",
            "published",
            "status <> 'published' OR published_at IS NOT NULL",
        ),
        ("guideline_sections", "pages", "first_page >= 1 AND last_page >= first_page"),
        (
            "guideline_sections",
            "level",
            "(kind = 'section') = (parent_id IS NOT NULL)",
        ),
        ("guideline_sections", "role", "role IS NULL OR kind = 'section'"),
        (
            "guideline_sections",
            "title",
            "btrim(title) <> '' AND title IS NFC NORMALIZED AND title !~ '[ƣƢ]'",
        ),
        (
            "guideline_blocks",
            "place",
            "page >= 1 AND position >= 0 AND lock_version >= 1",
        ),
        // Search and hashes compare code points: one spelling of "ư" and of every accent. The raw
        // text keeps whatever the PDF held.
        (
            "guideline_blocks",
            "text",
            "markdown IS NFC NORMALIZED AND markdown !~ '[ƣƢ]'",
        ),
        (
            "guideline_blocks",
            "approved",
            "status <> 'approved' OR (reviewed_at IS NOT NULL AND btrim(markdown) <> '')",
        ),
    ] {
        // Built only from the literals above...
        tx.query(AssertSqlSafe(format!("ALTER TABLE {table} ADD CONSTRAINT {table}_{name}_rule CHECK ({rule})")))
        .statement()
        .await?;
    }

    // An article has one "Chống chỉ định", so that looking one up can't find half of it...
    tx.query(
        "CREATE UNIQUE INDEX guideline_sections_role_unique \
         ON guideline_sections (parent_id, role) WHERE role IS NOT NULL",
    )
    .statement()
    .await?;

    Ok(())
}
