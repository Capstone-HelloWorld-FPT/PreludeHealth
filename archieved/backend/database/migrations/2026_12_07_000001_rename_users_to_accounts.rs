use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().rename("users", "accounts").await?;
    tx.schema().rename("user_roles", "account_roles").await?;

    // Renaming keeps the old index names, which later migrations would derive from the new ones...
    tx.schema()
        .alter("accounts", |table| {
            table.rename_index("users_email_unique", "accounts_email_unique");
            table.rename_index("users_provider_provider_id_unique", "accounts_provider_provider_id_unique");
        })
        .await?;

    tx.schema()
        .alter("account_roles", |table| {
            table.rename_column("user_id", "account_id");
            table.rename_index(
                "user_roles_user_id_role_id_context_unique",
                "account_roles_account_id_role_id_context_unique",
            );
        })
        .await?;

    tx.schema()
        .alter("refresh_tokens", |table| {
            table.rename_column("user_id", "account_id");
            table.rename_index("refresh_tokens_user_id_family_id_index", "refresh_tokens_account_id_family_id_index");
        })
        .await?;

    tx.schema()
        .alter("email_verification_codes", |table| {
            table.rename_column("user_id", "account_id");
            table.rename_index("email_verification_codes_user_id_index", "email_verification_codes_account_id_index");
        })
        .await?;

    for statement in [
        "ALTER SEQUENCE users_id_seq RENAME TO accounts_id_seq",
        "ALTER SEQUENCE user_roles_id_seq RENAME TO account_roles_id_seq",
        "ALTER TABLE account_roles RENAME CONSTRAINT user_roles_role_id_foreign TO account_roles_role_id_foreign",
        "ALTER TABLE account_roles RENAME CONSTRAINT user_roles_user_id_foreign TO account_roles_account_id_foreign",
        "ALTER TABLE refresh_tokens RENAME CONSTRAINT refresh_tokens_user_id_foreign \
         TO refresh_tokens_account_id_foreign",
        "ALTER TABLE email_verification_codes RENAME CONSTRAINT email_verification_codes_user_id_foreign \
         TO email_verification_codes_account_id_foreign",
        // PostgreSQL 18+ names NOT NULL constraints after the table and column; older versions have none...
        "DO $$ DECLARE r record; BEGIN \
         FOR r IN SELECT conrelid::regclass AS tbl, conname FROM pg_constraint \
         WHERE contype = 'n' AND conname ~ '^(users_|user_roles_)|_user_id_' \
         AND conrelid IN ('accounts'::regclass, 'account_roles'::regclass, \
         'refresh_tokens'::regclass, 'email_verification_codes'::regclass) LOOP \
         EXECUTE format('ALTER TABLE %s RENAME CONSTRAINT %I TO %I', r.tbl, r.conname, \
         replace(replace(replace(r.conname, 'user_roles_', 'account_roles_'), 'users_', 'accounts_'), \
         'user_id', 'account_id')); \
         END LOOP; END $$",
        // Stored names the code reads back as enums and permission nodes...
        "UPDATE permission_nodes SET subject_type = 'account' WHERE subject_type = 'user'",
        "UPDATE permission_nodes SET node = 'accounts.' || substr(node, 7) WHERE node LIKE 'users.%'",
        "UPDATE permission_audit_logs SET target_type = 'account' WHERE target_type = 'user'",
        "UPDATE permission_audit_logs SET action = 'account.' || substr(action, 6) WHERE action LIKE 'user.%'",
        "UPDATE permission_audit_logs SET metadata = jsonb_set(metadata, '{node}', \
         to_jsonb('accounts.' || substr(metadata->>'node', 7))) WHERE metadata->>'node' LIKE 'users.%'",
    ] {
        tx.query(statement).statement().await?;
    }

    Ok(())
}
