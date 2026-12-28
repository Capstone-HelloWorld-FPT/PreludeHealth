use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    ensure_changed_tables_are_empty(tx).await?;
    update_roadmaps(tx).await?;
    update_exercise_locks(tx).await?;
    update_proposals(tx).await?;
    update_treatment_consents(tx).await?;
    update_assignments(tx).await?;
    update_bookings(tx).await?;
    create_call_tasks(tx).await?;
    update_data_breaches(tx).await?;
    keep_one_in_force(tx).await
}

// The statuses, stages and kinds in these tables change meaning. The API has never written to them, so a row there is
// unexpected: stop before misreading it...
async fn ensure_changed_tables_are_empty(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "DO $$ DECLARE name text; has_rows boolean; BEGIN \
         FOREACH name IN ARRAY ARRAY['roadmap_versions', 'proposals', 'visits', 'conditions', 'therapy_orders', \
         'treatment_consents', 'assignment_requests'] LOOP \
         EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I)', name) INTO has_rows; \
         IF has_rows THEN RAISE EXCEPTION 'Table % has rows that this migration would misread', name; END IF; \
         END LOOP; END $$",
    )
    .statement()
    .await?;

    Ok(())
}

async fn update_roadmaps(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("roadmap_versions", |table| {
            table.drop_unique(["episode_id", "phase", "version_no"]);
            table.drop_column("phase");
            table.unique(["episode_id", "version_no"]);
            table.uuid("clinical_record_id").change();

            table
                .foreign_uuid("consent_root_id")
                .nullable()
                .index()
                .references("roadmap_versions");
            table
                .foreign_uuid("paused_by_record_id")
                .nullable()
                .index()
                .references("clinical_records");
            table.text("review_reason").nullable();
            table.text("review_note").nullable();
            table.timestamp("reviewed_at").nullable();
            table.small_integer("reminders_sent").default(0);
        })
        .await?;

    tx.schema()
        .alter("roadmap_items", |table| {
            table.rename_column("content", "dose");
        })
        .await?;

    tx.schema()
        .alter("roadmap_items", |table| {
            table.text("dose").nullable().change();
            table.text("home_support").nullable();
            table.text("home_stop_when").nullable();
        })
        .await?;

    tx.schema()
        .alter("conditions", |table| {
            table.string("stage").length(20).nullable().change();
            table.string("stage_source").length(10).nullable().change();
            table.text("clinical_stage_note").nullable();
        })
        .await
}

async fn update_exercise_locks(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("exercise_locks", |table| {
            table
                .foreign_uuid("clinical_record_id")
                .nullable()
                .index()
                .references("clinical_records");
            table.boolean("is_home_only").default(false);
        })
        .await
}

async fn update_proposals(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("proposals", |table| {
            table.string("kind").length(15).change();
            table
                .foreign_uuid("clinical_record_id")
                .nullable()
                .index()
                .references("clinical_records");
            table
                .foreign_uuid("draft_id")
                .nullable()
                .index()
                .references("roadmap_versions");
            table.small_integer("reminders_sent").default(0);
        })
        .await
}

async fn update_treatment_consents(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("treatment_consents", |table| {
            table.string("decider_type").length(20).change();
            table.string("decider_name");
        })
        .await
}

async fn update_assignments(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("assignments", |table| {
            table.boolean("is_assessment_only").default(false);
        })
        .await?;

    tx.schema()
        .alter("assignment_requests", |table| {
            table
                .foreign_id("from_account_id")
                .nullable()
                .index()
                .references("accounts");
            table.foreign_id("to_account_id").nullable().index().references("accounts");
            table.text("handover_note").nullable();
            table
                .foreign_id("handover_by")
                .nullable()
                .index()
                .references("accounts");
        })
        .await?;

    tx.schema()
        .alter("therapy_orders", |table| {
            table.timestamp("waiting_reminded_at").nullable();
        })
        .await
}

async fn update_bookings(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("visits", |table| {
            table.text("cancel_note").nullable();
            table.timestamp("plan_alerted_at").nullable();
            table.date("due_from").nullable();
            table.date("due_until").nullable();
        })
        .await?;

    tx.schema()
        .alter("therapy_sessions", |table| {
            table.text("cancel_note").nullable();
        })
        .await?;

    tx.schema()
        .create("slot_waitlist_entries", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table.string("kind").length(15);
            table.date("wanted_from");
            table.date("wanted_until");
            table.foreign_id("created_by").index().references("accounts");
            table.timestamp("created_at").use_current();
            table.timestamp("ended_at").nullable();
        })
        .await
}

async fn create_call_tasks(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("call_tasks", |table| {
            table.uuid("id").primary();
            table.foreign_uuid("patient_id").index().references("patients");
            table
                .foreign_uuid("episode_id")
                .nullable()
                .index()
                .references("treatment_episodes");
            table.foreign_uuid("visit_id").nullable().index().references("visits");
            table
                .foreign_uuid("therapy_session_id")
                .nullable()
                .index()
                .references("therapy_sessions");
            table.string("kind").length(20);
            table.text("result").nullable();
            table.timestamp("created_at").use_current();
            table.timestamp("done_at").nullable();
            table.foreign_id("done_by").nullable().index().references("accounts");
        })
        .await
}

async fn update_data_breaches(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("data_breaches", |table| {
            table.text("severity").nullable().change();
            table.small_integer("attack_reminders_sent").default(0);
            table.small_integer("authority_reminders_sent").default(0);
            table.small_integer("patient_reminders_sent").default(0);
        })
        .await
}

async fn keep_one_in_force(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    for index in [
        "roadmap_versions_one_approved ON roadmap_versions (episode_id) WHERE status = 'approved'",
        "exercise_locks_one_per_item ON exercise_locks (roadmap_item_id, reason) \
         WHERE unlocked_at IS NULL AND clinical_record_id IS NOT NULL",
        "proposals_one_pending ON proposals (episode_id, kind) WHERE status = 'pending'",
        "assignments_one_main_doctor ON assignments (episode_id) \
         WHERE ended_at IS NULL AND doctor_id IS NOT NULL AND assign_role = 'primary'",
        "assignments_one_therapist_per_skill ON assignments (episode_id, skill) \
         WHERE ended_at IS NULL AND therapist_id IS NOT NULL AND NOT is_assessment_only",
        "assignment_requests_one_pending ON assignment_requests (episode_id, kind) \
         WHERE status = 'pending' AND episode_id IS NOT NULL",
        "visits_one_replacement ON visits (replaces_visit_id) WHERE replaces_visit_id IS NOT NULL",
        "therapy_sessions_one_replacement ON therapy_sessions (replaces_session_id) \
         WHERE replaces_session_id IS NOT NULL",
        "call_tasks_one_open_per_visit ON call_tasks (visit_id, kind) WHERE done_at IS NULL AND visit_id IS NOT NULL",
        "call_tasks_one_open_per_session ON call_tasks (therapy_session_id, kind) \
         WHERE done_at IS NULL AND therapy_session_id IS NOT NULL",
    ] {
        tx.query(laravel::db::sqlx::AssertSqlSafe(format!("CREATE UNIQUE INDEX {index}")))
            .statement()
            .await?;
    }

    Ok(())
}
