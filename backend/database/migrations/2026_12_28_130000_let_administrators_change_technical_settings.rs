use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "INSERT INTO permission_nodes (subject_type, subject_id, node, allowed, created_at, updated_at) \
         SELECT 'role', id, 'clinic.*', true, now(), now() FROM roles WHERE name = 'admin' \
         ON CONFLICT DO NOTHING",
    )
    .statement()
    .await?;

    Ok(())
}
