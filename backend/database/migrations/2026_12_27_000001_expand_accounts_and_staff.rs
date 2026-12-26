use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    ensure_dropped_tables_are_empty(tx).await?;
    update_accounts(tx).await?;
    rename_verification_codes(tx).await?;
    create_stored_files(tx).await?;
    update_staff_profiles(tx).await?;
    create_practice_registrations(tx).await?;
    create_clinic_operations(tx).await
}

// The tables below lose data in these migrations. The API has never written to them, so a row there is
// unexpected: stop before dropping it. Every patient, episode and document needs one of these rows,
// so this covers the tables that hang from them too...
async fn ensure_dropped_tables_are_empty(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "DO $$ DECLARE name text; has_rows boolean; BEGIN \
         FOREACH name IN ARRAY ARRAY['managers', 'receptionists', 'curators', 'caregivers', 'doctors', \
         'therapists', 'view_levels', 'qa_histories'] LOOP \
         EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I)', name) INTO has_rows; \
         IF has_rows THEN RAISE EXCEPTION 'Table % has rows that this migration would lose', name; END IF; \
         END LOOP; END $$",
    )
    .statement()
    .await?;

    Ok(())
}

async fn update_accounts(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("accounts", |table| {
            table.drop_constrained_foreign_id("manager_id");
            table.timestamp("phone_verified_at").nullable();
        })
        .await?;

    tx.schema().drop("managers").await
}

// Renaming keeps the old constraint and sequence names, which later migrations would derive from the new one...
async fn rename_verification_codes(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .rename("email_verification_codes", "verification_codes")
        .await?;

    tx.schema()
        .alter("verification_codes", |table| {
            table.rename_index(
                "email_verification_codes_account_id_index",
                "verification_codes_account_id_index",
            );
            table.big_integer("account_id").nullable().change();
            table.string("phone").length(15).nullable();
            table.string("purpose").length(20).default("verify_email");
        })
        .await?;

    tx.query(
        "DO $$ DECLARE r record; BEGIN \
         FOR r IN SELECT conname FROM pg_constraint \
         WHERE conrelid = 'verification_codes'::regclass AND conname LIKE 'email\\_verification\\_codes\\_%' LOOP \
         EXECUTE format('ALTER TABLE verification_codes RENAME CONSTRAINT %I TO %I', r.conname, substr(r.conname, 7)); \
         END LOOP; END $$",
    )
    .statement()
    .await?;
    tx.query("ALTER SEQUENCE email_verification_codes_id_seq RENAME TO verification_codes_id_seq")
        .statement()
        .await?;

    Ok(())
}

async fn create_stored_files(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("stored_files", |table| {
            table.uuid("id").primary();
            table.string("kind").length(20);
            table.string("object_key").length(500).unique();
            table.string("mime_type").length(100);
            table.big_integer("size_bytes");
            table.char("sha256").length(64);
            table.string("key_ref").length(100);
            table
                .foreign_id("uploaded_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("created_at").use_current();
            table.timestamp("deleted_at").nullable();
        })
        .await
}

// Licences move to `practice_registrations`, and a therapist may now have several skills.
async fn update_staff_profiles(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("doctors", |table| {
            table.drop_column("license_no");
            table.string("employment_type").length(15).default("full_time");
            table.boolean("is_department_head").default(false);
        })
        .await?;

    tx.schema()
        .alter("therapists", |table| {
            table.drop_column("therapy_type");
        })
        .await?;

    tx.schema()
        .create("therapist_skills", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("therapist_id")
                .references("therapists")
                .column("account_id");
            table.string("skill").length(10);

            table.unique(["therapist_id", "skill"]);
        })
        .await
}

async fn create_practice_registrations(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("practice_registrations", |table| {
            table.uuid("id").primary();
            table.foreign_id("account_id").references("accounts");
            table.integer("version_no");
            table.string("license_no").length(30);
            table.text("practice_scope");
            table.date("license_expires_on").nullable();
            table.date("practising_since").nullable();
            table.string("other_workplace").nullable();
            table.string("status").length(15);
            table.date("submitted_on").nullable();
            table.date("completed_on").nullable();
            table
                .foreign_uuid("evidence_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table.timestamp("created_at").use_current();
            table.timestamp("ended_at").nullable();

            table.unique(["account_id", "version_no"]);
        })
        .await?;

    tx.schema()
        .create("practice_hours", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("registration_id")
                .index()
                .references("practice_registrations");
            table.string("place").length(10);
            table.small_integer("weekday");
            table.time("starts_at");
            table.time("ends_at");
        })
        .await
}

async fn create_clinic_operations(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("work_shifts", |table| {
            table.uuid("id").primary();
            table.foreign_id("account_id").index().references("accounts");
            table.date("work_date");
            table.string("period").length(10);
            table.time("starts_at");
            table.time("ends_at");
            table.small_integer("slot_minutes");
            table.small_integer("slot_capacity");
            table.string("status").length(15);
            table.boolean("no_conflict_confirmed").default(false);
            table
                .foreign_id("confirmed_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("confirmed_at").nullable();
        })
        .await?;

    tx.schema()
        .create("clinic_settings", |table| {
            table.uuid("id").primary();
            table.string("setting_key").length(50);
            table.integer("version_no");
            table.jsonb("value");
            table.text("reason").nullable();
            table.foreign_id("changed_by").index().references("accounts");
            table.timestamp("created_at").use_current();

            table.unique(["setting_key", "version_no"]);
        })
        .await?;

    tx.schema()
        .create("head_delegations", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("head_doctor_id")
                .index()
                .references("doctors")
                .column("account_id");
            table
                .foreign_id("delegate_doctor_id")
                .index()
                .references("doctors")
                .column("account_id");
            table.string("kind").length(15);
            table.date("starts_on");
            table.date("ends_on").nullable();
            table
                .foreign_uuid("document_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table
                .foreign_uuid("approval_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("created_at").use_current();
            table.timestamp("revoked_at").nullable();
        })
        .await
}
