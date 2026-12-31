-- +goose Up
-- create "practice_reports" table
CREATE TABLE "practice_reports" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "due_on" date NULL, "reported_on" date NULL, "reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "practice_reports_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "practicereport_account_id" to table: "practice_reports"
CREATE INDEX "practicereport_account_id" ON "practice_reports" ("account_id");

-- +goose Down
-- reverse: create index "practicereport_account_id" to table: "practice_reports"
DROP INDEX "practicereport_account_id";
-- reverse: create "practice_reports" table
DROP TABLE "practice_reports";
