use laravel::db::AnyTransaction;

// Needs pgvector installed on the PostgreSQL server, and fails without it.
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().ensure_vector_extension().await?;

    tx.schema()
        .alter("document_sections", |table| {
            table.vector("embedding", 1536).nullable();
        })
        .await
}
