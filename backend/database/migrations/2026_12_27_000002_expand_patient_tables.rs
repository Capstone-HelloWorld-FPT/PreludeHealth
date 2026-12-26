use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    update_patients(tx).await?;
    create_patient_records(tx).await?;
    replace_consents(tx).await?;
    update_caregiver_links(tx).await
}

async fn update_patients(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("patients", |table| {
            table.big_integer("account_id").nullable().change();
            table.drop_foreign(["created_by"]);
            table.foreign(["created_by"]).references("accounts", ["id"]);
            table.string("first_name").nullable();
            table.string("middle_name").nullable();
            table.string("last_name").nullable();
            table.date("date_of_birth").nullable();
            table.string("biological_sex").nullable();
            table.string("phone").length(15).nullable();
            table.string("email").nullable();
            table.char("nationality").length(2).nullable();
            table.string("id_type").length(15).nullable();
            table.text("insurance_no_enc").nullable();
            table.string("contact_name").nullable();
            table.string("contact_phone").length(15).nullable();
            table.text("visit_reason").nullable();
            table.boolean("is_pending_id").default(false);
            table.boolean("is_pending_capacity").default(false);
            table.integer("version_no").default(1);
            table
                .foreign_uuid("merged_into_id")
                .nullable()
                .index()
                .references("patients");
            table.date("deceased_on").nullable();
        })
        .await
}

async fn create_patient_records(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("patient_profile_versions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").references("patients");
            table.integer("version_no");
            table.text("snapshot_enc");
            table.jsonb("changed_fields");
            table.foreign_id("changed_by").index().references("accounts");
            table.timestamp("created_at").use_current();

            table.unique(["patient_id", "version_no"]);
        })
        .await?;

    tx.schema()
        .create("emergency_records", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").unique().references("patients");
            table.small_integer("estimated_age").nullable();
            table.timestamp("arrived_at");
            table.text("medicines_used").nullable();
            table.text("injury_site").nullable();
            table.timestamp("called_113_at").nullable();
            table.string("transferred_to").nullable();
            table.text("treatment_note").nullable();
            table
                .foreign_uuid("refusal_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table.foreign_id("recorded_by").index().references("accounts");
        })
        .await?;

    tx.schema()
        .create("representatives", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table.foreign_id("account_id").nullable().index().references("accounts");
            table.string("rep_type").length(15);
            table.string("full_name");
            table.string("phone").length(15).nullable();
            table.text("national_id_enc").nullable();
            table.string("relationship").length(50).nullable();
            table.string("document_type").length(30).nullable();
            table
                .foreign_uuid("document_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("started_at");
            table.timestamp("ended_at").nullable();
            table.text("end_reason").nullable();
        })
        .await?;

    tx.schema()
        .create("symptom_rules", |table| {
            table.uuid("id").primary();
            table.integer("version_no");
            table.string("code").length(20);
            table.string("label");
            table.string("severity").length(15);
            table.string("measure").length(15).nullable();
            table.small_integer("min_value").nullable();
            table.small_integer("max_value").nullable();
            table
                .foreign_uuid("patient_id")
                .nullable()
                .index()
                .references("patients");
            table.boolean("is_fixed").default(false);
            table
                .foreign_id("approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("approved_at").nullable();
        })
        .await
}

// One table now holds the consents of patients, caregivers and representatives.
async fn replace_consents(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().drop("patient_consents").await?;

    tx.schema().drop("caregiver_consents").await?;

    tx.schema()
        .create("consents", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("patient_id")
                .nullable()
                .index()
                .references("patients");
            table.foreign_uuid("term_id").index().references("terms");
            table.string("decision").length(10);
            table.string("method").length(10);
            table.timestamp("decided_at").use_current();
            table.foreign_id("account_id").nullable().index().references("accounts");
            table
                .foreign_uuid("representative_id")
                .nullable()
                .index()
                .references("representatives");
            table
                .foreign_id("assisted_by")
                .nullable()
                .index()
                .references("accounts");
            table
                .foreign_uuid("evidence_file_id")
                .nullable()
                .index()
                .references("stored_files");
        })
        .await
}

// The invite code is now part of the link, which has no caregiver until the code is used.
async fn update_caregiver_links(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("caregiver_links", |table| {
            table.drop_constrained_foreign_id("invite_code_id");
            table.drop_column("is_representative");
            table.big_integer("caregiver_id").nullable().change();
            table.drop_foreign(["caregiver_id"]);
            table.foreign(["caregiver_id"]).references("accounts", ["id"]);
            table.timestamp("linked_at").nullable().change();
            table.string("code").length(8).nullable().unique();
            table.timestamp("code_expires_at").nullable();
            table.timestamp("code_used_at").nullable();
            table.string("end_reason").length(30).nullable();
        })
        .await?;

    tx.schema().drop("invite_codes").await?;

    tx.schema()
        .alter("caregiver_permissions", |table| {
            table.boolean("can_view_schedule").default(true);
            table.boolean("can_view_progress").default(false);
            table.foreign_id("granted_by").nullable().index().references("accounts");
            table
                .foreign_uuid("evidence_file_id")
                .nullable()
                .index()
                .references("stored_files");
        })
        .await
}
