use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    // Only a clinic with made-up data ever fills this table...
    tx.schema()
        .create("test_messages", |table| {
            table.uuid("id").primary();
            table.string("phone").length(20);
            table.text("text");
            table.timestamp("sent_at").index();
        })
        .await
}
