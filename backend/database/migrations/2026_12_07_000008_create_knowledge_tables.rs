use laravel::db::{AnyTransaction, col};

// `document_sections.embedding` (pgvector) comes in its own migration once production runs pgvector...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    create_documents(tx).await?;
    create_tests(tx).await?;
    create_answers(tx).await
}

async fn create_documents(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("documents", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("curator_id")
                .index()
                .references("curators")
                .column("account_id");
            table
                .foreign_uuid("replaces_document_id")
                .nullable()
                .unique()
                .references("documents")
                .null_on_delete();
            table.string("code").length(50);
            table.string("title");
            table.string("issued_by").length(150);
            table.date("effective_from");
            table.timestamp("expired_at").nullable();
            table.string("status").length(15);
            table.string("file_path").length(500);
            table.char("file_hash").length(64).unique();
        })
        .await?;

    tx.schema()
        .create("view_levels", |table| {
            table.uuid("id").primary();
            table.string("code").length(10).unique();
            table.string("name").length(50);
            table.small_integer("rank").unique();
        })
        .await?;

    tx.schema()
        .create("document_sections", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("document_id").index().references("documents");
            table.foreign_uuid("view_level_id").index().references("view_levels");
            table.string("heading");
            table.text("content");
            table.integer("page_from").nullable();
            table.integer("sort_order");
        })
        .await
}

async fn create_tests(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("test_questions", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("curator_id")
                .index()
                .references("curators")
                .column("account_id");
            table.text("question");
            table.text("expected_answer");
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("test_results", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("document_id").index().references("documents");
            table.foreign_uuid("question_id").index().references("test_questions");
            table.boolean("passed");
            table.text("actual_answer");
            table.timestamp("run_at").use_current();
        })
        .await
}

async fn create_answers(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("qa_histories", |table| {
            table.uuid("id").primary();
            table.foreign_id("account_id").index().references("accounts");
            table
                .foreign_id("curator_id")
                .nullable()
                .index()
                .references("curators")
                .column("account_id")
                .null_on_delete();
            table.text("question");
            table.text("answer").nullable();
            table.string("detail_level").length(10);
            table.boolean("has_source").default(false);
            table.string("curator_status").length(15).nullable();
            table.timestamp("asked_at").use_current();
        })
        .await?;

    tx.schema()
        .create("citations", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("section_id").index().references("document_sections");
            table
                .foreign_uuid("roadmap_item_id")
                .nullable()
                .index()
                .references("roadmap_items");
            table.foreign_uuid("qa_id").nullable().index().references("qa_histories");
            table.text("quote");
            table.integer("page").nullable();

            table.check(
                "citations_one_source_check",
                col("roadmap_item_id").is_not_null() & col("qa_id").is_null()
                    | col("roadmap_item_id").is_null() & col("qa_id").is_not_null(),
            );
        })
        .await
}
