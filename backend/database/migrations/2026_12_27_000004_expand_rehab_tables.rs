use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    create_techniques(tx).await?;
    merge_roadmaps_into_versions(tx).await?;
    create_therapy_sessions(tx).await?;
    create_alerts(tx).await?;
    update_exercise_sessions(tx).await?;
    update_symptom_reports(tx).await?;
    update_proposals(tx).await?;
    drop_replaced_tables(tx).await
}

async fn create_techniques(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("techniques", |table| {
            table.uuid("id").primary();
            table.string("code").length(20).unique();
            table.string("name");
            table.string("skill").length(10);
            table
                .foreign_uuid("section_id")
                .nullable()
                .index()
                .references("document_sections");
            table.boolean("is_active").default(false);
            table
                .foreign_id("approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("approved_at").nullable();
        })
        .await?;

    tx.schema()
        .create("technique_conditions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("technique_id").index().references("techniques");
            table.string("kind").length(20);
            table.string("factor_code").length(40);
            table.string("operator").length(10);
            table.string("threshold").length(20).nullable();
            table.boolean("is_region_bound").default(false);
            table
                .foreign_uuid("section_id")
                .nullable()
                .index()
                .references("document_sections");
            table
                .foreign_id("approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
        })
        .await?;

    tx.schema()
        .create("technique_prerequisites", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("technique_id").references("techniques");
            table
                .foreign_uuid("requires_technique_id")
                .index()
                .references("techniques");

            table
                .unique(["technique_id", "requires_technique_id"])
                .name("technique_prerequisites_pair_unique");
        })
        .await
}

// A version now belongs to its episode directly, and a prescribed exercise is a roadmap item.
async fn merge_roadmaps_into_versions(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("roadmap_versions", |table| {
            table.drop_unique(["roadmap_id", "version_no"]);
            table.drop_constrained_foreign_id("roadmap_id");
            table.foreign_uuid("episode_id").references("treatment_episodes");
            table.string("phase").length(10);
            table.string("source").length(10).default("manual");
            table.string("ai_model").length(50).nullable();
            table
                .foreign_uuid("clinical_record_id")
                .nullable()
                .index()
                .references("clinical_records");
            table
                .foreign_uuid("condition_id")
                .nullable()
                .index()
                .references("conditions");
            table
                .foreign_uuid("based_on_version_id")
                .nullable()
                .index()
                .references("roadmap_versions");
            table
                .foreign_id("created_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("needs_review_at").nullable();
            table.timestamp("paused_at").nullable();
            table.text("pause_reason").nullable();

            table.unique(["episode_id", "phase", "version_no"]);
        })
        .await?;

    tx.schema()
        .alter("roadmap_items", |table| {
            table.drop_column("keep_reason");
            table
                .foreign_uuid("technique_id")
                .nullable()
                .index()
                .references("techniques");
            table.string("frequency").length(50).nullable();
            table.text("stop_signs").nullable();
            table.boolean("is_home").default(false);
            table.string("home_days").length(20).nullable();
            table.small_integer("home_times_per_day").nullable();
            table.string("fit_group").length(15).nullable();
            table.text("group_reason").nullable();
            table.string("origin").length(15).nullable();
            table.text("safety_note").nullable();
        })
        .await
}

async fn create_therapy_sessions(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("therapy_sessions", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table.foreign_uuid("order_id").index().references("therapy_orders");
            table
                .foreign_id("therapist_id")
                .index()
                .references("therapists")
                .column("account_id");
            table
                .foreign_id("covering_therapist_id")
                .nullable()
                .index()
                .references("therapists")
                .column("account_id");
            table.foreign_uuid("shift_id").index().references("work_shifts");
            table.timestamp("starts_at");
            table.timestamp("ends_at");
            table.string("status").length(15);
            table.boolean("is_assessment_only").default(false);
            table.timestamp("checked_in_at").nullable();
            table.small_integer("systolic").nullable();
            table.small_integer("diastolic").nullable();
            table.small_integer("pulse").nullable();
            table.string("precheck_severity").length(15).nullable();
            table.text("not_done_reason").nullable();
            table.text("note").nullable();
            table
                .foreign_id("cancelled_by")
                .nullable()
                .index()
                .references("accounts");
            table.timestamp("cancelled_at").nullable();
            table.string("cancel_reason").length(30).nullable();
            table
                .foreign_uuid("replaces_session_id")
                .nullable()
                .index()
                .references("therapy_sessions");
        })
        .await?;

    tx.schema()
        .create("incident_reports", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("therapy_session_id")
                .nullable()
                .index()
                .references("therapy_sessions");
            table.foreign_id("reported_by").index().references("accounts");
            table.timestamp("occurred_at");
            table.string("place");
            table.text("description");
            table.string("initial_severity").length(15);
            table.text("affected_person").nullable();
            table.text("handling").nullable();
            table.boolean("is_patient_informed").default(false);
            table.string("witness").nullable();
            table.string("harm_level").length(5).nullable();
            table.string("incident_group").length(50).nullable();
            table.string("cause_group").length(50).nullable();
            table.text("prevention").nullable();
            table
                .foreign_id("reviewed_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("reviewed_at").nullable();
            table.timestamp("created_at").use_current();
        })
        .await
}

async fn create_alerts(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("alerts", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table.string("source").length(15);
            table.string("severity").length(15);
            table.string("sign_code").length(20).nullable();
            table.string("status").length(15);
            table
                .foreign_id("assigned_doctor_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("accept_due_at").nullable();
            table.timestamp("result_due_at").nullable();
            table.timestamp("accepted_at").nullable();
            table.string("result").length(20).nullable();
            table.text("result_note").nullable();
            table
                .foreign_id("closed_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("closed_at").nullable();
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("contact_attempts", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table.foreign_uuid("alert_id").nullable().index().references("alerts");
            table.foreign_id("called_by").index().references("accounts");
            table.timestamp("called_at");
            table.string("phone").length(15).nullable();
            table.string("answered_by").nullable();
            table.string("result").length(20);
            table.text("note").nullable();
            table.date("next_call_on").nullable();
        })
        .await
}

async fn update_exercise_sessions(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("exercise_sessions", |table| {
            table.drop_check("exercise_sessions_one_marker_check");
            table.drop_constrained_foreign_id("rehab_exercise_id");
            table.drop_constrained_foreign_id("patient_id");
            table.drop_constrained_foreign_id("caregiver_id");
            table.drop_constrained_foreign_id("therapist_id");
            table
                .foreign_uuid("roadmap_item_id")
                .index()
                .references("roadmap_items");
            table.foreign_id("marked_by").index().references("accounts");
            table
                .foreign_uuid("therapy_session_id")
                .nullable()
                .index()
                .references("therapy_sessions");
            table.integer("version_no").default(1);
            table
                .foreign_uuid("replaces_id")
                .nullable()
                .unique()
                .references("exercise_sessions");
            table.text("skip_reason").nullable();
            table.small_integer("sets").nullable();
            table.small_integer("reps").nullable();
            table.text("reaction").nullable();
            table.boolean("is_self_confirmed").default(false);
            table
                .foreign_uuid("video_file_id")
                .nullable()
                .unique()
                .references("stored_files");
            table.string("video_verdict").length(15).nullable();
            table.text("video_comment").nullable();
            table
                .foreign_id("video_reviewed_by")
                .nullable()
                .index()
                .references("accounts");
            table.uuid("client_key").nullable().unique();
            table.timestamp("received_at").nullable();
        })
        .await
}

async fn update_symptom_reports(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("symptom_reports", |table| {
            table.uuid("session_id").nullable().change();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_uuid("rule_id")
                .nullable()
                .index()
                .references("symptom_rules");
            table.foreign_uuid("alert_id").nullable().index().references("alerts");
            table.string("source").length(15).default("home");
            table
                .foreign_id("reported_by")
                .nullable()
                .index()
                .references("accounts");
            table.uuid("client_key").nullable().unique();
            table.timestamp("received_at").nullable();
        })
        .await?;

    tx.schema()
        .create("exercise_locks", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_uuid("roadmap_item_id")
                .nullable()
                .index()
                .references("roadmap_items");
            table.string("reason").length(20);
            table.foreign_uuid("alert_id").nullable().index().references("alerts");
            table
                .foreign_uuid("finding_id")
                .nullable()
                .index()
                .references("clinical_findings");
            table
                .foreign_uuid("section_id")
                .nullable()
                .index()
                .references("document_sections");
            table.timestamp("locked_at");
            table
                .foreign_id("unlocked_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("unlocked_at").nullable();
            table.text("unlock_reason").nullable();
        })
        .await
}

async fn update_proposals(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("proposals", |table| {
            table.drop_constrained_foreign_id("roadmap_id");
            table.string("target_stage").length(20).nullable().change();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table.string("kind").length(10).default("stage");
            table
                .foreign_uuid("roadmap_version_id")
                .nullable()
                .index()
                .references("roadmap_versions");
            table
                .foreign_uuid("condition_id")
                .nullable()
                .index()
                .references("conditions");
            table
                .foreign_uuid("therapy_session_id")
                .nullable()
                .index()
                .references("therapy_sessions");
            table.jsonb("changes").nullable();
        })
        .await
}

async fn drop_replaced_tables(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema().drop("rehab_exercises").await?;

    tx.schema().drop("roadmaps").await?;

    tx.schema().drop("caregivers").await
}
