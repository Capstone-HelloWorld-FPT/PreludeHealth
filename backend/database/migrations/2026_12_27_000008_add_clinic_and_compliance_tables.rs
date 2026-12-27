use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    update_accounts_and_staff(tx).await?;
    update_clinical_tables(tx).await?;
    create_clinic_closures(tx).await?;
    create_account_violations(tx).await?;
    create_complaints(tx).await?;
    create_data_requests(tx).await?;
    create_data_breaches(tx).await
}

async fn update_accounts_and_staff(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("accounts", |table| {
            table.small_integer("failed_login_count").default(0);
            table.timestamp("locked_until").nullable();
        })
        .await?;

    tx.schema()
        .alter("refresh_tokens", |table| {
            table.string("area").length(10).default("personal");
            table.timestamp("last_active_at").nullable();
        })
        .await?;

    for staff in ["doctors", "therapists"] {
        tx.schema()
            .alter(staff, |table| {
                table.small_integer("max_patients").nullable().change();
            })
            .await?;
    }

    Ok(())
}

async fn update_clinical_tables(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("terms", |table| {
            table.text("change_summary").nullable();
            table
                .foreign_id("published_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("published_at").nullable();
        })
        .await?;

    tx.schema()
        .alter("clinical_records", |table| {
            table.string("discharge_paper_issuer").nullable();
            table.date("discharge_paper_date").nullable();
            table.text("discharge_paper_missing_reason").nullable();
        })
        .await?;

    tx.schema()
        .alter("qa_histories", |table| {
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
        })
        .await?;

    // Required without a default: the API has never written a session, and this fails if one exists...
    tx.schema()
        .alter("therapy_sessions", |table| {
            table.foreign_id("created_by").index().references("accounts");
        })
        .await
}

async fn create_clinic_closures(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("clinic_closures", |table| {
            table.uuid("id").primary();
            table.date("closed_on");
            table.string("period").length(10);
            table.string("kind").length(15);
            table.string("note").nullable();
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("created_at").use_current();
        })
        .await
}

async fn create_account_violations(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("account_violations", |table| {
            table.uuid("id").primary();
            table.foreign_id("account_id").index().references("accounts");
            table.string("kind").length(10);
            table.text("reason");
            table.text("evidence");
            table.foreign_id("recorded_by").index().references("accounts");
            table.timestamp("created_at").use_current();
            table
                .foreign_id("unlocked_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("unlocked_at").nullable();
            table.text("unlock_reason").nullable();
        })
        .await
}

async fn create_complaints(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("complaints", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("account_id")
                .nullable()
                .index()
                .references("accounts");
            table
                .foreign_uuid("patient_id")
                .nullable()
                .index()
                .references("patients");
            table.string("sender_name");
            table.string("sender_phone").length(15).nullable();
            table.string("channel").length(10);
            table.string("category").length(15);
            table.text("content");
            table
                .foreign_id("received_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("received_at");
            table.timestamp("acknowledged_at").nullable();
            table.date("due_on");
            table.date("extended_to").nullable();
            table.text("extension_reason").nullable();
            table
                .foreign_id("assigned_to")
                .nullable()
                .index()
                .references("accounts");
            table.string("status").length(15);
            table.text("answer").nullable();
            table
                .foreign_id("answered_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("answered_at").nullable();
        })
        .await
}

async fn create_data_requests(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("data_requests", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("patient_id")
                .nullable()
                .index()
                .references("patients");
            table
                .foreign_id("account_id")
                .nullable()
                .index()
                .references("accounts");
            table
                .foreign_uuid("representative_id")
                .nullable()
                .index()
                .references("representatives");
            table.string("kind").length(15);
            table.string("channel").length(10);
            table.text("content");
            table
                .foreign_id("received_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("received_at");
            table.timestamp("acknowledged_at").nullable();
            table.boolean("is_third_party_needed").default(false);
            table.date("due_on");
            table.date("extended_to").nullable();
            table.text("extension_reason").nullable();
            table
                .foreign_id("handled_by")
                .nullable()
                .index()
                .references("accounts");
            table.string("status").length(15);
            table.text("result_note").nullable();
            table.text("kept_data_reason").nullable();
            table.timestamp("completed_at").nullable();
        })
        .await
}

async fn create_data_breaches(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("data_breaches", |table| {
            table.uuid("id").primary();
            table.timestamp("detected_at");
            table.foreign_id("reported_by").index().references("accounts");
            table.boolean("is_attack").default(false);
            table.text("data_kinds");
            table.integer("affected_count").nullable();
            table.text("consequences").nullable();
            table.text("actions_taken").nullable();
            table.string("severity").length(15).nullable();
            table
                .foreign_id("concluded_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("concluded_at").nullable();
            table.timestamp("attack_reported_at").nullable();
            table.timestamp("authority_notified_at").nullable();
            table.timestamp("patients_notified_at").nullable();
            table.timestamp("resolved_at").nullable();
            table.timestamp("created_at").use_current();
        })
        .await
}
