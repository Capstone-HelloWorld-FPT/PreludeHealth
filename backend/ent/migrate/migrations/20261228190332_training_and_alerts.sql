-- +goose Up
-- create "alerts" table
CREATE TABLE "alerts" ("id" uuid NOT NULL, "level" character varying NOT NULL, "symptoms" jsonb NOT NULL, "note" text NULL, "reported_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "is_false_alarm" boolean NOT NULL DEFAULT false, "outcome" text NULL, "closed_at" timestamptz NULL, "episode_id" uuid NOT NULL, "reported_by" bigint NOT NULL, "closed_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "alerts_accounts_closer" FOREIGN KEY ("closed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "alerts_accounts_reporter" FOREIGN KEY ("reported_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "alerts_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "alerts_one_open" to table: "alerts"
CREATE UNIQUE INDEX "alerts_one_open" ON "alerts" ("episode_id") WHERE (closed_at IS NULL);
-- modify "therapy_sessions" table
ALTER TABLE "therapy_sessions" ADD COLUMN "systolic" bigint NULL, ADD COLUMN "diastolic" bigint NULL, ADD COLUMN "pulse" bigint NULL, ADD COLUMN "note" text NULL, ADD COLUMN "recorded_at" timestamptz NULL, ADD COLUMN "recorded_by" bigint NULL, ADD CONSTRAINT "therapy_sessions_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- create "exercise_results" table
CREATE TABLE "exercise_results" ("id" uuid NOT NULL, "result" character varying NOT NULL, "reason" text NULL, "done_on" date NOT NULL, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "roadmap_item_id" uuid NOT NULL, "therapy_session_id" uuid NULL, "recorded_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "exercise_results_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_results_roadmap_items_roadmap_item" FOREIGN KEY ("roadmap_item_id") REFERENCES "roadmap_items" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_results_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_results_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "exerciseresult_episode_id_done_on" to table: "exercise_results"
CREATE INDEX "exerciseresult_episode_id_done_on" ON "exercise_results" ("episode_id", "done_on");
-- create index "exerciseresult_therapy_session_id_roadmap_item_id" to table: "exercise_results"
CREATE UNIQUE INDEX "exerciseresult_therapy_session_id_roadmap_item_id" ON "exercise_results" ("therapy_session_id", "roadmap_item_id");
-- modify "techniques" table
ALTER TABLE "techniques" ADD COLUMN "reference" character varying NOT NULL DEFAULT '', ADD COLUMN "usual_time" character varying NOT NULL DEFAULT '', ADD COLUMN "reviewed_at" timestamptz NULL, ADD COLUMN "reviewed_by" bigint NULL, ADD CONSTRAINT "techniques_accounts_reviewer" FOREIGN KEY ("reviewed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- create "uploads" table
CREATE TABLE "uploads" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "content_type" character varying NOT NULL, "size_bytes" bigint NOT NULL, "created_at" timestamptz NOT NULL, "uploaded_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "uploads_accounts_uploader" FOREIGN KEY ("uploaded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- the first exercises, out of use until the clinic approves each one
INSERT INTO "techniques" ("id", "code", "name", "skill", "is_active", "reference", "usual_time") VALUES
  (gen_random_uuid(), '34', 'Nằm sang ngồi', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 34, trang 121', '10–20 phút'),
  (gen_random_uuid(), '35', 'Ngồi giữ thăng bằng', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 35, trang 125', '10–20 phút'),
  (gen_random_uuid(), '36', 'Ngồi sang đứng', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 36, trang 128', '15–20 phút'),
  (gen_random_uuid(), '37', 'Đứng giữ thăng bằng', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 37, trang 132', '15–20 phút'),
  (gen_random_uuid(), '32', 'Đứng và đi', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 32, trang 115', '20–30 phút'),
  (gen_random_uuid(), '42', 'Đi với gậy', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 42, trang 149', '20–30 phút')
ON CONFLICT ("code") DO NOTHING;

-- +goose Down
-- reverse: create "uploads" table
DROP TABLE "uploads";
-- reverse: modify "techniques" table
ALTER TABLE "techniques" DROP CONSTRAINT "techniques_accounts_reviewer", DROP COLUMN "reviewed_by", DROP COLUMN "reviewed_at", DROP COLUMN "usual_time", DROP COLUMN "reference";
-- reverse: create index "exerciseresult_therapy_session_id_roadmap_item_id" to table: "exercise_results"
DROP INDEX "exerciseresult_therapy_session_id_roadmap_item_id";
-- reverse: create index "exerciseresult_episode_id_done_on" to table: "exercise_results"
DROP INDEX "exerciseresult_episode_id_done_on";
-- reverse: create "exercise_results" table
DROP TABLE "exercise_results";
-- reverse: modify "therapy_sessions" table
ALTER TABLE "therapy_sessions" DROP CONSTRAINT "therapy_sessions_accounts_recorder", DROP COLUMN "recorded_by", DROP COLUMN "recorded_at", DROP COLUMN "note", DROP COLUMN "pulse", DROP COLUMN "diastolic", DROP COLUMN "systolic";
-- reverse: create index "alerts_one_open" to table: "alerts"
DROP INDEX "alerts_one_open";
-- reverse: create "alerts" table
DROP TABLE "alerts";
