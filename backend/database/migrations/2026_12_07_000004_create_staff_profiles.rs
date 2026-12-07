use laravel::db::AnyTransaction;

// A staff profile shares its account's key. Permissions still come from roles; these rows only
// hold what each job needs to record...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    for profile in ["managers", "receptionists", "curators"] {
        tx.schema()
            .create(profile, |table| {
                table
                    .foreign_id("account_id")
                    .primary()
                    .references("accounts")
                    .cascade_on_delete();
            })
            .await?;
    }

    tx.schema()
        .create("doctors", |table| {
            table
                .foreign_id("account_id")
                .primary()
                .references("accounts")
                .cascade_on_delete();
            table.string("license_no").length(30).unique();
            table.small_integer("max_patients");
        })
        .await?;

    tx.schema()
        .create("therapists", |table| {
            table
                .foreign_id("account_id")
                .primary()
                .references("accounts")
                .cascade_on_delete();
            table.string("therapy_type").length(10);
            table.small_integer("max_patients");
        })
        .await?;

    tx.schema()
        .alter("accounts", |table| {
            table.string("status").length(20).default("active");
            table
                .foreign_id("manager_id")
                .nullable()
                .index()
                .references("managers")
                .column("account_id")
                .null_on_delete();
        })
        .await?;

    tx.schema()
        .alter("refresh_tokens", |table| {
            table
                .foreign_id("replaced_by_id")
                .nullable()
                .unique()
                .references("refresh_tokens")
                .null_on_delete();
            table.string("user_agent").nullable();
            table.ip_address("ip_address").nullable();
        })
        .await
}
