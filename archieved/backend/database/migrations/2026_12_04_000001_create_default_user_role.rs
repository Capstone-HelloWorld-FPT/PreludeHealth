use laravel::db::AnyTransaction;

// Every account holds this role without a membership row, so granting a permission to it grants
// it to everyone. Its name is fixed: the code finds it by name, and roles can't be renamed...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "INSERT INTO roles (name, display_name, description, weight, created_at, updated_at) \
         VALUES ('user', 'User', 'Every account holds this role.', 0, now(), now()) \
         ON CONFLICT (name) DO NOTHING",
    )
    .statement()
    .await?;

    Ok(())
}
