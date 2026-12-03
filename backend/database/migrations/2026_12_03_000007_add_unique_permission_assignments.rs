use laravel::db::AnyTransaction;

// The same role may be held, or inherited, once per context: a user may be a doctor in two
// clinics, but not twice in the same one...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("user_roles", |table| {
            table.drop_index(["user_id", "role_id"]);
            table.unique(["user_id", "role_id", "context"]);
        })
        .await?;

    tx.schema()
        .alter("role_parents", |table| {
            table.drop_index(["role_id", "parent_role_id"]);
            table.unique(["role_id", "parent_role_id", "context"]);
        })
        .await?;

    tx.schema()
        .alter("permission_nodes", |table| {
            table.unique(["subject_type", "subject_id", "node", "context"]);
        })
        .await
}
