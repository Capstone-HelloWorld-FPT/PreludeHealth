-- +goose Up
-- create "therapy_session_revisions" table
CREATE TABLE "therapy_session_revisions" ("id" uuid NOT NULL, "number" bigint NOT NULL, "systolic" bigint NULL, "diastolic" bigint NULL, "pulse" bigint NULL, "note" text NULL, "results" jsonb NOT NULL, "recorded_at" timestamptz NOT NULL, "replaced_at" timestamptz NOT NULL, "replace_reason" text NOT NULL, "therapy_session_id" uuid NOT NULL, "recorded_by" bigint NOT NULL, "replaced_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "therapy_session_revisions_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_session_revisions_accounts_replacer" FOREIGN KEY ("replaced_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_session_revisions_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "therapysessionrevision_therapy_session_id_number" to table: "therapy_session_revisions"
CREATE UNIQUE INDEX "therapysessionrevision_therapy_session_id_number" ON "therapy_session_revisions" ("therapy_session_id", "number");

-- +goose Down
-- reverse: create index "therapysessionrevision_therapy_session_id_number" to table: "therapy_session_revisions"
DROP INDEX "therapysessionrevision_therapy_session_id_number";
-- reverse: create "therapy_session_revisions" table
DROP TABLE "therapy_session_revisions";
