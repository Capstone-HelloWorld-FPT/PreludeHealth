-- +goose Up
-- modify "episode_closures" table
ALTER TABLE "episode_closures" ADD COLUMN "checklist" jsonb NULL, ADD COLUMN "follow_up_on" date NULL;
-- modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" ADD COLUMN "skip_streak_told_on" date NULL, ADD COLUMN "skip_rate_told_on" date NULL, ADD COLUMN "is_long_stay_told" boolean NOT NULL DEFAULT false, ADD COLUMN "continues_episode_id" uuid NULL;
-- create "absence_reviews" table
CREATE TABLE "absence_reviews" ("id" uuid NOT NULL, "direction" character varying NOT NULL, "reason" text NOT NULL, "contact_by" date NULL, "is_head_agreed" boolean NULL, "head_note" text NULL, "head_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "created_by" bigint NOT NULL, "head_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "absence_reviews_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "absence_reviews_accounts_head" FOREIGN KEY ("head_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "absence_reviews_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "absencereview_episode_id" to table: "absence_reviews"
CREATE INDEX "absencereview_episode_id" ON "absence_reviews" ("episode_id");
-- create "outages" table
CREATE TABLE "outages" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "started_at" timestamptz NOT NULL, "ended_at" timestamptz NULL, "note" text NULL, "paper_sheets" bigint NULL, "closed_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "recorded_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "outages_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- modify "patients" table
ALTER TABLE "patients" ADD COLUMN "training_address" text NULL, ADD COLUMN "reported_dead_at" timestamptz NULL;
-- create "backfill_entries" table
CREATE TABLE "backfill_entries" ("id" uuid NOT NULL, "sheet_number" bigint NOT NULL, "kind" character varying NOT NULL, "occurred_at" timestamptz NOT NULL, "content" text NOT NULL, "is_conflict" boolean NOT NULL DEFAULT false, "kept" character varying NULL, "chosen_by" bigint NULL, "created_at" timestamptz NOT NULL, "outage_id" uuid NOT NULL, "patient_id" uuid NOT NULL, "therapy_session_id" uuid NULL, "roadmap_item_id" uuid NULL, "entered_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "backfill_entries_accounts_enterer" FOREIGN KEY ("entered_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_outages_outage" FOREIGN KEY ("outage_id") REFERENCES "outages" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_roadmap_items_roadmap_item" FOREIGN KEY ("roadmap_item_id") REFERENCES "roadmap_items" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "backfillentry_outage_id_sheet_number" to table: "backfill_entries"
CREATE UNIQUE INDEX "backfillentry_outage_id_sheet_number" ON "backfill_entries" ("outage_id", "sheet_number");
-- create "caregiver_links" table
CREATE TABLE "caregiver_links" ("id" uuid NOT NULL, "code_hash" character varying NOT NULL, "code_expires_at" timestamptz NOT NULL, "status" character varying NOT NULL DEFAULT 'invited', "end_reason" character varying NULL, "groups" jsonb NOT NULL, "ends_on" date NULL, "decided_at" timestamptz NULL, "ended_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "caregiver_id" bigint NULL, "created_by" bigint NOT NULL, "decided_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "caregiver_links_accounts_caregiver" FOREIGN KEY ("caregiver_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_links_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_links_accounts_decider" FOREIGN KEY ("decided_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_links_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "caregiver_links_code_hash_key" to table: "caregiver_links"
CREATE UNIQUE INDEX "caregiver_links_code_hash_key" ON "caregiver_links" ("code_hash");
-- create index "caregiverlink_caregiver_id" to table: "caregiver_links"
CREATE INDEX "caregiverlink_caregiver_id" ON "caregiver_links" ("caregiver_id");
-- create index "caregiverlink_patient_id" to table: "caregiver_links"
CREATE INDEX "caregiverlink_patient_id" ON "caregiver_links" ("patient_id");
-- create "death_reports" table
CREATE TABLE "death_reports" ("id" uuid NOT NULL, "informant" character varying NOT NULL, "informed_at" timestamptz NOT NULL, "died_on" date NULL, "mistaken_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "reported_by" bigint NOT NULL, "mistaken_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "death_reports_accounts_corrector" FOREIGN KEY ("mistaken_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "death_reports_accounts_reporter" FOREIGN KEY ("reported_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "death_reports_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "deathreport_patient_id" to table: "death_reports"
CREATE INDEX "deathreport_patient_id" ON "death_reports" ("patient_id");
-- create "downtime_packs" table
CREATE TABLE "downtime_packs" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "day" date NOT NULL, "patient_ids" jsonb NOT NULL, "openings" jsonb NOT NULL, "created_at" timestamptz NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "downtime_packs_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- modify "exercise_results" table
ALTER TABLE "exercise_results" ADD COLUMN "done_at" timestamptz NULL;
-- create "exercise_videos" table
CREATE TABLE "exercise_videos" ("id" uuid NOT NULL, "content_type" character varying NOT NULL, "size_bytes" bigint NOT NULL, "seconds" bigint NOT NULL, "created_at" timestamptz NOT NULL, "exercise_result_id" uuid NOT NULL, "episode_id" uuid NOT NULL, "uploaded_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "exercise_videos_accounts_uploader" FOREIGN KEY ("uploaded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_videos_exercise_results_exercise_result" FOREIGN KEY ("exercise_result_id") REFERENCES "exercise_results" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_videos_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "exercisevideo_episode_id" to table: "exercise_videos"
CREATE INDEX "exercisevideo_episode_id" ON "exercise_videos" ("episode_id");
-- create index "exercisevideo_exercise_result_id" to table: "exercise_videos"
CREATE UNIQUE INDEX "exercisevideo_exercise_result_id" ON "exercise_videos" ("exercise_result_id");
-- create "incident_reports" table
CREATE TABLE "incident_reports" ("id" uuid NOT NULL, "occurred_at" timestamptz NOT NULL, "place" character varying NOT NULL, "description" text NOT NULL, "assessment" character varying NOT NULL, "level" character varying NOT NULL, "affected_person" character varying NULL, "affected_condition" text NOT NULL, "first_aid" text NOT NULL, "is_patient_told" boolean NOT NULL, "is_family_told" boolean NOT NULL, "witnesses" text NULL, "incident_group" character varying NULL, "cause_group" character varying NULL, "prevention" text NULL, "prevention_due_on" date NOT NULL, "prevention_recorded_at" timestamptz NULL, "prevention_reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "reported_by" bigint NOT NULL, "prevention_recorded_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "incident_reports_accounts_prevention_recorder" FOREIGN KEY ("prevention_recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "incident_reports_accounts_reporter" FOREIGN KEY ("reported_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "incident_reports_prevention_rule" CHECK ((prevention IS NULL) = (prevention_recorded_at IS NULL)));
-- create index "incidentreport_prevention_due_on" to table: "incident_reports"
CREATE INDEX "incidentreport_prevention_due_on" ON "incident_reports" ("prevention_due_on");
-- create index "incidentreport_reported_by" to table: "incident_reports"
CREATE INDEX "incidentreport_reported_by" ON "incident_reports" ("reported_by");
-- create "staff_leaves" table
CREATE TABLE "staff_leaves" ("id" uuid NOT NULL, "last_day" date NOT NULL, "note" text NULL, "suspended_at" timestamptz NULL, "completed_at" timestamptz NULL, "cancelled_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "staff_leaves_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "staff_leaves_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "staffleave_account_id" to table: "staff_leaves"
CREATE INDEX "staffleave_account_id" ON "staff_leaves" ("account_id");
-- create "therapy_session_revisions" table
CREATE TABLE "therapy_session_revisions" ("id" uuid NOT NULL, "number" bigint NOT NULL, "systolic" bigint NULL, "diastolic" bigint NULL, "pulse" bigint NULL, "note" text NULL, "results" jsonb NOT NULL, "recorded_at" timestamptz NOT NULL, "replaced_at" timestamptz NOT NULL, "replace_reason" text NOT NULL, "therapy_session_id" uuid NOT NULL, "recorded_by" bigint NOT NULL, "replaced_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "therapy_session_revisions_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_session_revisions_accounts_replacer" FOREIGN KEY ("replaced_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_session_revisions_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "therapysessionrevision_therapy_session_id_number" to table: "therapy_session_revisions"
CREATE UNIQUE INDEX "therapysessionrevision_therapy_session_id_number" ON "therapy_session_revisions" ("therapy_session_id", "number");

-- +goose Down
-- reverse: create index "therapysessionrevision_therapy_session_id_number" to table: "therapy_session_revisions"
DROP INDEX "therapysessionrevision_therapy_session_id_number";
-- reverse: create "therapy_session_revisions" table
DROP TABLE "therapy_session_revisions";
-- reverse: create index "staffleave_account_id" to table: "staff_leaves"
DROP INDEX "staffleave_account_id";
-- reverse: create "staff_leaves" table
DROP TABLE "staff_leaves";
-- reverse: create index "incidentreport_reported_by" to table: "incident_reports"
DROP INDEX "incidentreport_reported_by";
-- reverse: create index "incidentreport_prevention_due_on" to table: "incident_reports"
DROP INDEX "incidentreport_prevention_due_on";
-- reverse: create "incident_reports" table
DROP TABLE "incident_reports";
-- reverse: create index "exercisevideo_exercise_result_id" to table: "exercise_videos"
DROP INDEX "exercisevideo_exercise_result_id";
-- reverse: create index "exercisevideo_episode_id" to table: "exercise_videos"
DROP INDEX "exercisevideo_episode_id";
-- reverse: create "exercise_videos" table
DROP TABLE "exercise_videos";
-- reverse: modify "exercise_results" table
ALTER TABLE "exercise_results" DROP COLUMN "done_at";
-- reverse: create "downtime_packs" table
DROP TABLE "downtime_packs";
-- reverse: create index "deathreport_patient_id" to table: "death_reports"
DROP INDEX "deathreport_patient_id";
-- reverse: create "death_reports" table
DROP TABLE "death_reports";
-- reverse: create index "caregiverlink_patient_id" to table: "caregiver_links"
DROP INDEX "caregiverlink_patient_id";
-- reverse: create index "caregiverlink_caregiver_id" to table: "caregiver_links"
DROP INDEX "caregiverlink_caregiver_id";
-- reverse: create index "caregiver_links_code_hash_key" to table: "caregiver_links"
DROP INDEX "caregiver_links_code_hash_key";
-- reverse: create "caregiver_links" table
DROP TABLE "caregiver_links";
-- reverse: create index "backfillentry_outage_id_sheet_number" to table: "backfill_entries"
DROP INDEX "backfillentry_outage_id_sheet_number";
-- reverse: create "backfill_entries" table
DROP TABLE "backfill_entries";
-- reverse: modify "patients" table
ALTER TABLE "patients" DROP COLUMN "reported_dead_at", DROP COLUMN "training_address";
-- reverse: create "outages" table
DROP TABLE "outages";
-- reverse: create index "absencereview_episode_id" to table: "absence_reviews"
DROP INDEX "absencereview_episode_id";
-- reverse: create "absence_reviews" table
DROP TABLE "absence_reviews";
-- reverse: modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" DROP COLUMN "continues_episode_id", DROP COLUMN "is_long_stay_told", DROP COLUMN "skip_rate_told_on", DROP COLUMN "skip_streak_told_on";
-- reverse: modify "episode_closures" table
ALTER TABLE "episode_closures" DROP COLUMN "follow_up_on", DROP COLUMN "checklist";
