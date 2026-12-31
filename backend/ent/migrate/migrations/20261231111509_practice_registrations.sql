-- +goose Up
-- create "practice_registrations" table
CREATE TABLE "practice_registrations" ("id" uuid NOT NULL, "version_no" bigint NOT NULL, "employment" character varying NOT NULL, "license_no" character varying NOT NULL, "scope" text NOT NULL, "practising_since" date NULL, "license_expires_on" date NULL, "other_workplace" character varying NULL, "hours" jsonb NOT NULL, "completed_on" date NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "practice_registrations_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "practice_registrations_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "practice_registrations_dates_rule" CHECK (license_expires_on >= practising_since));
-- create index "practiceregistration_account_id_version_no" to table: "practice_registrations"
CREATE UNIQUE INDEX "practiceregistration_account_id_version_no" ON "practice_registrations" ("account_id", "version_no");

-- +goose Down
-- reverse: create index "practiceregistration_account_id_version_no" to table: "practice_registrations"
DROP INDEX "practiceregistration_account_id_version_no";
-- reverse: create "practice_registrations" table
DROP TABLE "practice_registrations";
