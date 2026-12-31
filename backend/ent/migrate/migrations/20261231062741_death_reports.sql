-- +goose Up
-- modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" ADD COLUMN "is_long_stay_told" boolean NOT NULL DEFAULT false;
-- modify "patients" table
ALTER TABLE "patients" ADD COLUMN "reported_dead_at" timestamptz NULL;
-- create "death_reports" table
CREATE TABLE "death_reports" ("id" uuid NOT NULL, "informant" character varying NOT NULL, "informed_at" timestamptz NOT NULL, "died_on" date NULL, "mistaken_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "reported_by" bigint NOT NULL, "mistaken_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "death_reports_accounts_corrector" FOREIGN KEY ("mistaken_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "death_reports_accounts_reporter" FOREIGN KEY ("reported_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "death_reports_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "deathreport_patient_id" to table: "death_reports"
CREATE INDEX "deathreport_patient_id" ON "death_reports" ("patient_id");

-- +goose Down
-- reverse: create index "deathreport_patient_id" to table: "death_reports"
DROP INDEX "deathreport_patient_id";
-- reverse: create "death_reports" table
DROP TABLE "death_reports";
-- reverse: modify "patients" table
ALTER TABLE "patients" DROP COLUMN "reported_dead_at";
-- reverse: modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" DROP COLUMN "is_long_stay_told";
