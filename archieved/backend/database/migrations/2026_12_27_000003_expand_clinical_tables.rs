use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    replace_visits(tx).await?;
    create_capacity_assessments(tx).await?;
    update_clinical_records(tx).await?;
    create_therapy_orders(tx).await?;
    update_assignments(tx).await?;
    create_episode_closures(tx).await?;
    create_treatment_consents(tx).await
}

async fn replace_visits(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("treatment_episodes", |table| {
            table
                .foreign_uuid("continues_episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table.date("home_follow_until").nullable();
            table.timestamp("hospitalized_at").nullable();
            table.string("hospital_name").nullable();
            table.date("next_call_on").nullable();
        })
        .await?;

    tx.schema().drop("follow_up_visits").await?;

    tx.schema().drop("receptionists").await?;

    tx.schema()
        .create("visits", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_id("doctor_id")
                .index()
                .references("doctors")
                .column("account_id");
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("scheduled_at").nullable();
            table.string("status").length(15);
            table.text("note").nullable();
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table.string("visit_kind").length(15).default("follow_up");
            table.date("planned_week").nullable();
            table.small_integer("tolerance_days").nullable();
            table
                .foreign_uuid("shift_id")
                .nullable()
                .index()
                .references("work_shifts");
            table.timestamp("ends_at").nullable();
            table
                .foreign_id("covering_doctor_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.string("patient_choice").length(10).nullable();
            table.timestamp("checked_in_at").nullable();
            table
                .foreign_id("cancelled_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("cancelled_at").nullable();
            table.string("cancel_reason").length(30).nullable();
            table
                .foreign_uuid("replaces_visit_id")
                .nullable()
                .index()
                .references("visits");
        })
        .await
}

async fn create_capacity_assessments(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("capacity_assessments", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_id("doctor_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.foreign_uuid("visit_id").nullable().index().references("visits");
            table.boolean("can_consent");
            table.text("reason");
            table.timestamp("assessed_at");
        })
        .await
}

async fn update_clinical_records(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("clinical_records", |table| {
            table.drop_unique(["episode_id"]);
            table.index(["episode_id"]);
            table.string("stroke_type").length(20).nullable().change();
            table.string("affected_side").length(10).nullable().change();
            table.integer("version_no").default(1);
            table.foreign_uuid("visit_id").nullable().index().references("visits");
            table.boolean("is_stroke").default(true);
            table.time("onset_time").nullable();
            table.boolean("is_new_stroke_suspected").default(false);
            table.boolean("is_outpatient_fit").nullable();
            table.text("outpatient_fit_reason").nullable();
            table.text("comorbidities").nullable();
            table.text("current_medicines").nullable();
            table
                .foreign_uuid("discharge_paper_file_id")
                .nullable()
                .index()
                .references("stored_files");
        })
        .await?;

    tx.schema()
        .create("clinical_findings", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("clinical_record_id")
                .index()
                .references("clinical_records");
            table.string("factor_code").length(40);
            table.string("body_region").length(20).nullable();
            table.string("value").length(10);
            table.small_integer("grade").nullable();
            table.date("examined_on");
        })
        .await?;

    tx.schema()
        .create("treatment_goals", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table
                .foreign_uuid("clinical_record_id")
                .nullable()
                .index()
                .references("clinical_records");
            table.text("description");
            table.text("measure");
            table.date("review_on");
            table.text("patient_wish").nullable();
            table.string("result").length(15).nullable();
            table
                .foreign_id("created_by")
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("created_at").use_current();
        })
        .await
}

async fn create_therapy_orders(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("therapy_orders", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table
                .foreign_id("doctor_id")
                .index()
                .references("doctors")
                .column("account_id");
            table
                .foreign_uuid("roadmap_version_id")
                .nullable()
                .index()
                .references("roadmap_versions");
            table.string("kind").length(15);
            table.string("skill").length(10);
            table.small_integer("session_count").nullable();
            table
                .foreign_id("preferred_therapist_id")
                .nullable()
                .index()
                .references("therapists")
                .column("account_id");
            table.string("status").length(15);
            table.timestamp("created_at").use_current();
            table.timestamp("ended_at").nullable();
        })
        .await?;

    tx.schema()
        .alter("conditions", |table| {
            table
                .foreign_uuid("clinical_record_id")
                .nullable()
                .index()
                .references("clinical_records");
            table
                .foreign_uuid("order_id")
                .nullable()
                .index()
                .references("therapy_orders");
            table.small_integer("fim").nullable();
            table.string("clinical_stage").length(15).nullable();
            table.string("clinical_stage_status").length(10).nullable();
            table
                .foreign_id("confirmed_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
        })
        .await
}

async fn update_assignments(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("assignments", |table| {
            table
                .foreign_uuid("order_id")
                .nullable()
                .index()
                .references("therapy_orders");
            table.string("skill").length(10).nullable();
            table
                .foreign_id("approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.text("handover_note").nullable();
        })
        .await?;

    tx.schema()
        .create("assignment_requests", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table
                .foreign_uuid("order_id")
                .nullable()
                .index()
                .references("therapy_orders");
            table.string("kind").length(20);
            table.text("reason");
            table.string("status").length(15);
            table.foreign_id("requested_by").index().references("accounts");
            table
                .foreign_id("decided_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.text("decision_reason").nullable();
            table.timestamp("expires_at").nullable();
            table.timestamp("created_at").use_current();
            table.timestamp("decided_at").nullable();
        })
        .await
}

async fn create_episode_closures(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("episode_closures", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table.string("reason").length(25);
            table.text("evidence");
            table.string("transferred_to").nullable();
            table
                .foreign_id("requested_by")
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("requested_at");
            table.date("due_on").nullable();
            table.string("commitment_method").length(10).nullable();
            table
                .foreign_uuid("commitment_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table.timestamp("commitment_signed_at").nullable();
            table
                .foreign_id("approver_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.boolean("is_self_approved").default(false);
            table.string("decision").length(10).nullable();
            table.text("decision_reason").nullable();
            table.timestamp("decided_at").nullable();
            table.text("summary").nullable();
            table
                .foreign_id("summary_signed_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("summary_signed_at").nullable();
        })
        .await
}

async fn create_treatment_consents(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("treatment_consents", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table
                .foreign_uuid("roadmap_version_id")
                .nullable()
                .index()
                .references("roadmap_versions");
            table
                .foreign_id("explained_by")
                .index()
                .references("doctors")
                .column("account_id");
            table.string("decider_type").length(15);
            table
                .foreign_uuid("representative_id")
                .nullable()
                .index()
                .references("representatives");
            table
                .foreign_id("decider_doctor_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.string("decision").length(10);
            table.text("reason").nullable();
            table.string("method").length(10);
            table
                .foreign_uuid("evidence_file_id")
                .nullable()
                .index()
                .references("stored_files");
            table.timestamp("decided_at");
        })
        .await
}
