use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("users", |table| {
            table.drop_column("name");
            table.string("first_name");
            table.string("middle_name").nullable();
            table.string("last_name");
            table.string("biological_sex").nullable();
            table.date("date_of_birth").nullable();
            table.string("password").nullable().change();
            table.string("provider").nullable();
            table.string("provider_id").nullable();

            table.unique(["provider", "provider_id"]);
        })
        .await
}
