-- +goose Up
-- create index "call_tasks_one_open_per_episode" to table: "call_tasks"
CREATE UNIQUE INDEX "call_tasks_one_open_per_episode" ON "call_tasks" ("episode_id", "kind") WHERE ((done_at IS NULL) AND (episode_id IS NOT NULL));
-- create index "call_tasks_one_open_per_patient" to table: "call_tasks"
CREATE UNIQUE INDEX "call_tasks_one_open_per_patient" ON "call_tasks" ("patient_id", "kind") WHERE ((done_at IS NULL) AND (episode_id IS NULL) AND (visit_id IS NULL) AND (therapy_session_id IS NULL));
-- drop index "notification_account_id_created_at" from table: "notifications"
DROP INDEX "notification_account_id_created_at";
-- create index "notification_account_id_id" to table: "notifications"
CREATE INDEX "notification_account_id_id" ON "notifications" ("account_id", "id");
-- modify "visits" table
ALTER TABLE "visits" ADD CONSTRAINT "visits_time_rule" CHECK (((starts_at IS NULL) = (ends_at IS NULL)) AND ((starts_at IS NOT NULL) OR ((status)::text = ANY ((ARRAY['planned'::character varying, 'cancelled'::character varying])::text[]))));

-- +goose Down
-- reverse: modify "visits" table
ALTER TABLE "visits" DROP CONSTRAINT "visits_time_rule";
-- reverse: create index "notification_account_id_id" to table: "notifications"
DROP INDEX "notification_account_id_id";
-- reverse: drop index "notification_account_id_created_at" from table: "notifications"
CREATE INDEX "notification_account_id_created_at" ON "notifications" ("account_id", "created_at");
-- reverse: create index "call_tasks_one_open_per_patient" to table: "call_tasks"
DROP INDEX "call_tasks_one_open_per_patient";
-- reverse: create index "call_tasks_one_open_per_episode" to table: "call_tasks"
DROP INDEX "call_tasks_one_open_per_episode";
