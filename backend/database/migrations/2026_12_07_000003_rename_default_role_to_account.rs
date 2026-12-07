use laravel::db::AnyTransaction;

// The code finds the default role by name, so this rename ships with `Role::DEFAULT`. Its display
// name only follows when nobody has edited it...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "UPDATE roles SET \
         display_name = CASE WHEN display_name = 'User' THEN 'Account' ELSE display_name END, \
         name = 'account', updated_at = now() \
         WHERE name = 'user'",
    )
    .statement()
    .await?;

    Ok(())
}
