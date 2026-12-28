use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    create_patients(tx).await?;
    create_consents(tx).await?;
    create_caregiver_links(tx).await
}

async fn create_patients(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("caregivers", |table| {
            table
                .foreign_id("account_id")
                .primary()
                .references("accounts")
                .cascade_on_delete();
            table.timestamp("otp_verified_at").nullable();
        })
        .await?;

    tx.schema()
        .create("patients", |table| {
            table.uuid("id").primary();
            table.foreign_id("account_id").unique().references("accounts");
            table
                .foreign_id("created_by")
                .index()
                .references("receptionists")
                .column("account_id");
            table.text("national_id_enc").nullable();
            table.char("national_id_hash").length(64).nullable().unique();
            table.string("address").nullable();
            table.string("profile_status").length(20);
            table.timestamp("created_at").use_current();
        })
        .await
}

async fn create_consents(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("terms", |table| {
            table.uuid("id").primary();
            table.string("purpose_code").length(30);
            table.string("version").length(10);
            table.boolean("is_required").default(false);
            table.text("content");
            table.date("effective_from");

            table.unique(["purpose_code", "version"]);
        })
        .await?;

    tx.schema()
        .create("patient_consents", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table.foreign_uuid("term_id").index().references("terms");
            table.string("decision").length(10);
            table.string("method").length(10);
            table.timestamp("decided_at").use_current();
        })
        .await?;

    tx.schema()
        .create("caregiver_consents", |table| {
            table.uuid("id").primary();
            table
                .foreign_id("caregiver_id")
                .index()
                .references("caregivers")
                .column("account_id");
            table.foreign_uuid("term_id").index().references("terms");
            table.string("decision").length(10);
            table.string("method").length(10);
            table.timestamp("decided_at").use_current();
        })
        .await
}

async fn create_caregiver_links(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("invite_codes", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table.string("code").length(8).unique();
            table.timestamp("expires_at");
            table.timestamp("used_at").nullable();
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("caregiver_links", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_id("caregiver_id")
                .index()
                .references("caregivers")
                .column("account_id");
            table.foreign_uuid("invite_code_id").unique().references("invite_codes");
            table.boolean("is_representative").default(false);
            table.string("status").length(10);
            table.timestamp("linked_at").use_current();
            table.timestamp("ended_at").nullable();
        })
        .await?;

    tx.schema()
        .create("caregiver_permissions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("link_id").references("caregiver_links");
            table.integer("version_no");
            table.boolean("can_view_record").default(false);
            table.boolean("can_view_roadmap").default(false);
            table.boolean("can_mark_exercise").default(false);
            table.boolean("can_ask_ai").default(false);
            table.timestamp("valid_until").nullable();
            table.timestamp("created_at").use_current();

            table.unique(["link_id", "version_no"]);
        })
        .await
}
