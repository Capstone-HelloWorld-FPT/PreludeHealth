use laravel::db::{AnyTransaction, col};

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    create_episodes(tx).await?;
    create_care_team(tx).await
}

async fn create_episodes(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("treatment_episodes", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table.string("condition_code").length(20);
            table.string("status").length(20);
            table.timestamp("admitted_at");
            table.timestamp("discharged_at").nullable();
        })
        .await?;

    tx.schema()
        .create("clinical_records", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .unique()
                .references("treatment_episodes");
            table.text("diagnosis");
            table.string("stroke_type").length(20);
            table.string("affected_side").length(10);
            table.date("onset_date").nullable();
            table.boolean("onset_estimated").default(false);
            table.text("medical_history").nullable();
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("updated_at").use_current();
        })
        .await?;

    tx.schema()
        .create("conditions", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table.small_integer("nihss").nullable();
            table.small_integer("mrs").nullable();
            table.small_integer("barthel").nullable();
            table.string("stage").length(20);
            table.string("stage_source").length(10);
            table.text("override_reason").nullable();
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("recorded_at").use_current();
        })
        .await
}

async fn create_care_team(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("assignments", |table| {
            table.uuid("id").primary();
            table
                .foreign_uuid("episode_id")
                .index()
                .references("treatment_episodes");
            table
                .foreign_id("doctor_id")
                .nullable()
                .index()
                .references("doctors")
                .column("account_id");
            table
                .foreign_id("therapist_id")
                .nullable()
                .index()
                .references("therapists")
                .column("account_id");
            table.string("assign_role").length(15);
            table.timestamp("started_at").use_current();
            table.timestamp("ended_at").nullable();
            table.text("end_reason").nullable();
            table.foreign_id("created_by").index().references("accounts");

            table.check(
                "assignments_one_assignee_check",
                col("doctor_id").is_not_null() & col("therapist_id").is_null()
                    | col("doctor_id").is_null() & col("therapist_id").is_not_null(),
            );
        })
        .await?;

    tx.schema()
        .create("discharge_checklists", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("episode_id").references("treatment_episodes");
            table.string("item_code").length(30);
            table.boolean("is_done").default(false);
            table.text("missing_reason").nullable();
            table.timestamp("checked_at").nullable();

            table.unique(["episode_id", "item_code"]);
        })
        .await?;

    tx.schema()
        .create("follow_up_visits", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_id("doctor_id")
                .index()
                .references("doctors")
                .column("account_id");
            table
                .foreign_id("receptionist_id")
                .index()
                .references("receptionists")
                .column("account_id");
            table.timestamp("scheduled_at");
            table.string("status").length(15);
            table.text("note").nullable();
        })
        .await
}
