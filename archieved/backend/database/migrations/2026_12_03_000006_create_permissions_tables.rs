use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("roles", |table| {
            table.id();
            table.string("name").unique();
            table.string("display_name");
            table.string("description").nullable();
            table.integer("weight").default(0);
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("role_parents", |table| {
            table.id();
            table.foreign_id("role_id").references("roles").cascade_on_delete();
            table.foreign_id("parent_role_id").references("roles").cascade_on_delete();
            table.jsonb("context").default("{}");
            table.timestamp("expires_at").nullable();
            table.timestamps();

            table.index(["role_id", "parent_role_id"]);
        })
        .await?;

    tx.schema()
        .create("user_roles", |table| {
            table.id();
            table.foreign_id("user_id").constrained().cascade_on_delete();
            table.foreign_id("role_id").references("roles").cascade_on_delete();
            table.jsonb("context").default("{}");
            table.timestamp("expires_at").nullable();
            table.timestamps();

            table.index(["user_id", "role_id"]);
        })
        .await?;

    tx.schema()
        .create("permission_nodes", |table| {
            table.id();
            table.string("subject_type");
            table.big_integer("subject_id");
            table.string("node");
            table.boolean("allowed").default(true);
            table.jsonb("context").default("{}");
            table.timestamp("expires_at").nullable();
            table.timestamps();

            table.index(["subject_type", "subject_id"]);
            table.index(["node"]);
        })
        .await?;

    tx.schema()
        .create("permission_audit_logs", |table| {
            table.id();
            table.foreign_id("actor_id").nullable().references("users").null_on_delete();
            table.string("action");
            table.string("target_type");
            table.big_integer("target_id");
            table.jsonb("metadata").default("{}");
            table.timestamp("created_at").use_current();

            table.index(["target_type", "target_id"]);
        })
        .await
}
