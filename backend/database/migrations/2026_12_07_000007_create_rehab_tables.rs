use laravel::db::{AnyTransaction, col};

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    create_roadmaps(tx).await?;
    create_exercises(tx).await?;
    create_proposals(tx).await
}

async fn create_roadmaps(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("roadmaps", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table.string("phase").length(10);
            table.string("status").length(20);
            table.timestamp("created_at").use_current();
        })
        .await?;

    tx.schema()
        .create("roadmap_versions", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("roadmap_id").references("roadmaps");
            table.integer("version_no");
            table.string("status").length(20);
            table.text("reason").nullable();
            table
                .foreign_id("approved_by")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table.timestamp("approved_at").nullable();
            table.timestamp("created_at").use_current();

            table.unique(["roadmap_id", "version_no"]);
        })
        .await?;

    tx.schema()
        .create("roadmap_items", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("roadmap_version_id")
                .index()
                .references("roadmap_versions");
            table.string("title");
            table.text("content");
            table.string("label").length(20);
            table.text("keep_reason").nullable();
            table.integer("sort_order");
        })
        .await
}

async fn create_exercises(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("rehab_exercises", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("roadmap_version_id")
                .index()
                .references("roadmap_versions");
            table.string("name").length(150);
            table.text("instructions");
            table.string("frequency").length(50);
            table.text("stop_signs").nullable();
            table.boolean("is_home").default(false);
        })
        .await?;

    tx.schema()
        .create("exercise_sessions", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("rehab_exercise_id")
                .index()
                .references("rehab_exercises");
            table.foreign_uuid("patient_id").nullable().index().references("patients");
            table
                .foreign_id("caregiver_id")
                .nullable()
                .index()
                .references("caregivers")
                .column("account_id");
            table
                .foreign_id("therapist_id")
                .nullable()
                .index()
                .references("therapists")
                .column("account_id");
            table.string("result").length(10);
            table.text("note").nullable();
            table.timestamp("done_at").use_current();

            // Exactly one person marks a session: the patient, a caregiver or a therapist...
            table.check(
                "exercise_sessions_one_marker_check",
                col("patient_id").is_not_null() & col("caregiver_id").is_null() & col("therapist_id").is_null()
                    | col("patient_id").is_null() & col("caregiver_id").is_not_null() & col("therapist_id").is_null()
                    | col("patient_id").is_null() & col("caregiver_id").is_null() & col("therapist_id").is_not_null(),
            );
        })
        .await?;

    tx.schema()
        .create("symptom_reports", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("session_id")
                .index()
                .references("exercise_sessions");
            table.text("symptoms");
            table.string("severity").length(15);
            table.timestamp("reported_at").use_current();
        })
        .await
}

async fn create_proposals(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("proposals", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("roadmap_id").index().references("roadmaps");
            table
                .foreign_id("therapist_id")
                .index()
                .references("therapists")
                .column("account_id");
            table
                .foreign_id("doctor_id")
                .index()
                .references("doctors")
                .column("account_id");
            table.string("target_stage").length(20);
            table.text("reason");
            table.text("evidence").nullable();
            table.string("status").length(10);
            table.text("decision_reason").nullable();
            table.timestamp("created_at").use_current();
            table.timestamp("decided_at").nullable();
        })
        .await
}
