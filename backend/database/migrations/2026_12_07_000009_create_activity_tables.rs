use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("access_logs", |table| {
            table.uuid("id").primary();
            table.foreign_id("account_id").index().references("accounts");
            table.foreign_uuid("patient_id").nullable().index().references("patients");
            table.string("actor_role").length(20);
            table.string("action").length(40);
            table.string("result").length(10);
            table.integer("permission_version").nullable();
            table.ip_address("ip_address").nullable();
            table.string("device").length(200).nullable();
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("notifications", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("account_id")
                .index()
                .references("accounts")
                .cascade_on_delete();
            table.string("type").length(30);
            table.string("title");
            table.text("body");
            table.timestamp("read_at").nullable();
            table.timestamp("created_at").use_current();
        })
        .await
}
