use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    update_documents(tx).await?;
    create_document_reviews(tx).await?;
    update_questions(tx).await?;
    create_knowledge_graph(tx).await
}

async fn update_documents(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("documents", |table| {
            table.drop_constrained_foreign_id("replaces_document_id");
            table.drop_foreign(["curator_id"]);
            table.foreign(["curator_id"]).references("accounts", ["id"]);
            table.date("issued_on").nullable();
            table.string("source_url").length(500).nullable();
            table.date("later_docs_checked_on").nullable();
            table.string("later_docs_url").length(500).nullable();
            table.timestamp("activated_at").nullable();
            table.text("suspend_reason").nullable();
            table.timestamp("graph_synced_at").nullable();
        })
        .await?;

    tx.schema()
        .alter("document_sections", |table| {
            table.drop_constrained_foreign_id("view_level_id");
            table.string("view_level").length(10);
            table.string("section_no").length(30).nullable();
            table.string("status").length(15).default("draft");
            table.boolean("is_safety").default(false);
            table
                .foreign_id("reviewed_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("reviewed_at").nullable();
            table
                .foreign_id("safety_approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("safety_approved_at").nullable();
            table
                .foreign_uuid("replaces_section_id")
                .nullable()
                .index()
                .references("document_sections");
        })
        .await?;

    tx.schema().drop("view_levels").await
}

async fn create_document_reviews(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("document_replacements", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("document_id").index().references("documents");
            table
                .foreign_uuid("replaced_document_id")
                .index()
                .references("documents");
            table.string("scope").length(10);
            table.string("clause").length(100).nullable();
        })
        .await?;

    tx.schema()
        .create("document_pages", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("document_id").references("documents");
            table.integer("page_no");
            table.string("status").length(15);
            table.integer("char_count");
            table.small_integer("confidence").nullable();
            table.text("content");
            table.foreign_id("edited_by").nullable().index().references("accounts");
            table.timestamp("edited_at").nullable();

            table.unique(["document_id", "page_no"]);
        })
        .await?;

    tx.schema()
        .create("document_error_reports", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("document_id").index().references("documents");
            table
                .foreign_uuid("section_id")
                .nullable()
                .index()
                .references("document_sections");
            table.foreign_id("reported_by").index().references("accounts");
            table.text("reason");
            table.string("status").length(15);
            table.text("reply").nullable();
            table.foreign_id("handled_by").nullable().index().references("accounts");
            table.timestamp("created_at").use_current();
            table.timestamp("resolved_at").nullable();
        })
        .await
}

async fn update_questions(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("test_questions", |table| {
            table.drop_foreign(["curator_id"]);
            table.foreign(["curator_id"]).references("accounts", ["id"]);
        })
        .await?;

    tx.schema()
        .alter("qa_histories", |table| {
            table.drop_constrained_foreign_id("curator_id");
            table.drop_column("curator_status");
            table
                .foreign_uuid("patient_id")
                .nullable()
                .index()
                .references("patients");
        })
        .await?;

    tx.schema().drop("curators").await?;

    tx.schema()
        .create("unanswered_questions", |table| {
            table.uuid("id").primary();
            table.text("question_redacted");
            table.string("status").length(15);
            table.foreign_id("curator_id").nullable().index().references("accounts");
            table.text("note").nullable();
            table.timestamp("created_at").use_current();
        })
        .await
}

// PostgreSQL holds the graph; Neo4j only keeps a copy of it to search.
async fn create_knowledge_graph(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("knowledge_nodes", |table| {
            table.uuid("id").primary();
            table.string("label").length(30);
            table.string("name");
            table.jsonb("props");
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("knowledge_node_sections", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("node_id").references("knowledge_nodes");
            table.foreign_uuid("section_id").index().references("document_sections");

            table.unique(["node_id", "section_id"]);
        })
        .await?;

    tx.schema()
        .create("knowledge_edges", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("from_node_id").index().references("knowledge_nodes");
            table.foreign_uuid("to_node_id").index().references("knowledge_nodes");
            table.string("type").length(40);
            table.foreign_uuid("section_id").index().references("document_sections");
            table.string("status").length(15).default("draft");
            table.boolean("is_safety").default(false);
            table
                .foreign_id("reviewed_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("reviewed_at").nullable();
            table
                .foreign_id("safety_approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("safety_approved_at").nullable();
            table.timestamp("created_at").use_current();
        })
        .await
}
