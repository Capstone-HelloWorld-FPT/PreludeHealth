use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    protect_access_logs(tx).await?;

    // Entries for emergencies that access_logs refused. No foreign keys, so nothing refuses them here...
    tx.schema()
        .create("queued_access_logs", |table| {
            table.id();
            table.jsonb("entry");
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("client_requests", |table| {
            table.foreign_id("account_id").references("accounts").cascade_on_delete();
            table.uuid("client_key");
            table.string("action").length(40);
            table.jsonb("outcome").nullable();
            table.timestamp("created_at").use_current();

            table.primary(["account_id", "client_key"]);
        })
        .await
}

async fn protect_access_logs(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "CREATE FUNCTION refuse_access_log_change() RETURNS trigger LANGUAGE plpgsql AS $$ \
         BEGIN RAISE EXCEPTION 'access_logs is append-only'; END $$",
    )
    .statement()
    .await?;
    tx.query(
        "CREATE TRIGGER access_logs_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON access_logs \
         FOR EACH STATEMENT EXECUTE FUNCTION refuse_access_log_change()",
    )
    .statement()
    .await?;

    Ok(())
}
