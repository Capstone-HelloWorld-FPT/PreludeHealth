-- +goose Up
-- modify "patients" table
ALTER TABLE "patients" ADD COLUMN "biological_sex" character varying NULL, ADD COLUMN "phone" character varying NULL, ADD COLUMN "app_agreed_at" timestamptz NULL;
-- create "shifts" table
CREATE TABLE "shifts" ("id" uuid NOT NULL, "starts_at" timestamptz NOT NULL, "ends_at" timestamptz NOT NULL, "slot_minutes" bigint NOT NULL, "places" bigint NOT NULL, "cancelled_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "shifts_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "shifts_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "shifts_time_rule" CHECK (ends_at > starts_at));
-- create index "shift_account_id_starts_at" to table: "shifts"
CREATE INDEX "shift_account_id_starts_at" ON "shifts" ("account_id", "starts_at");
-- create index "shift_starts_at" to table: "shifts"
CREATE INDEX "shift_starts_at" ON "shifts" ("starts_at");
-- modify "therapy_sessions" table
ALTER TABLE "therapy_sessions" ADD CONSTRAINT "therapy_sessions_shifts_shift" FOREIGN KEY ("shift_id") REFERENCES "shifts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- modify "visits" table
ALTER TABLE "visits" ADD CONSTRAINT "visits_shifts_shift" FOREIGN KEY ("shift_id") REFERENCES "shifts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;

-- +goose Down
-- reverse: modify "visits" table
ALTER TABLE "visits" DROP CONSTRAINT "visits_shifts_shift";
-- reverse: modify "therapy_sessions" table
ALTER TABLE "therapy_sessions" DROP CONSTRAINT "therapy_sessions_shifts_shift";
-- reverse: create index "shift_starts_at" to table: "shifts"
DROP INDEX "shift_starts_at";
-- reverse: create index "shift_account_id_starts_at" to table: "shifts"
DROP INDEX "shift_account_id_starts_at";
-- reverse: create "shifts" table
DROP TABLE "shifts";
-- reverse: modify "patients" table
ALTER TABLE "patients" DROP COLUMN "app_agreed_at", DROP COLUMN "phone", DROP COLUMN "biological_sex";
