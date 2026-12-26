use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    update_logs_and_notifications(tx).await?;
    create_outages(tx).await
}

async fn update_logs_and_notifications(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("access_logs", |table| {
            table.big_integer("account_id").nullable().change();
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table.string("entity_type").length(40).nullable();
            table.string("entity_id").length(36).nullable();
            table
                .foreign_id("acting_for_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.jsonb("metadata").default("{}");
            table.timestamp("occurred_at").nullable();
        })
        .await?;

    tx.schema()
        .alter("notifications", |table| {
            table.big_integer("account_id").nullable().change();
            table
                .foreign_uuid("patient_id")
                .nullable()
                .index()
                .references("patients");
            table.string("channel").length(10).default("app");
            table.timestamp("sent_at").nullable();
        })
        .await
}

async fn create_outages(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("outages", |table| {
            table.uuid("id").primary();
            table.string("kind").length(15);
            table.timestamp("started_at");
            table.timestamp("ended_at").nullable();
            table.timestamp("paper_mode_at").nullable();
            table
                .foreign_id("paper_approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.integer("sheet_count").nullable();
            table
                .foreign_id("closed_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("closed_at").nullable();
        })
        .await?;

    tx.schema()
        .create("backfill_entries", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("outage_id").index().references("outages");
            table.string("sheet_no").length(20);
            table.string("entity_type").length(40);
            table.string("entity_id").length(36);
            table.timestamp("occurred_at");
            table.timestamp("entered_at");
            table.foreign_id("entered_by").index().references("accounts");
        })
        .await
}
