-- +goose Up
-- create "outages" table
CREATE TABLE "outages" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "started_at" timestamptz NOT NULL, "ended_at" timestamptz NULL, "note" text NULL, "paper_sheets" bigint NULL, "closed_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "recorded_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "outages_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create "backfill_entries" table
CREATE TABLE "backfill_entries" ("id" uuid NOT NULL, "sheet_number" bigint NOT NULL, "kind" character varying NOT NULL, "occurred_at" timestamptz NOT NULL, "content" text NOT NULL, "is_conflict" boolean NOT NULL DEFAULT false, "kept" character varying NULL, "chosen_by" bigint NULL, "created_at" timestamptz NOT NULL, "outage_id" uuid NOT NULL, "patient_id" uuid NOT NULL, "therapy_session_id" uuid NULL, "roadmap_item_id" uuid NULL, "entered_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "backfill_entries_accounts_enterer" FOREIGN KEY ("entered_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_outages_outage" FOREIGN KEY ("outage_id") REFERENCES "outages" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_roadmap_items_roadmap_item" FOREIGN KEY ("roadmap_item_id") REFERENCES "roadmap_items" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "backfill_entries_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "backfillentry_outage_id_sheet_number" to table: "backfill_entries"
CREATE UNIQUE INDEX "backfillentry_outage_id_sheet_number" ON "backfill_entries" ("outage_id", "sheet_number");

-- +goose Down
-- reverse: create index "backfillentry_outage_id_sheet_number" to table: "backfill_entries"
DROP INDEX "backfillentry_outage_id_sheet_number";
-- reverse: create "backfill_entries" table
DROP TABLE "backfill_entries";
-- reverse: create "outages" table
DROP TABLE "outages";
