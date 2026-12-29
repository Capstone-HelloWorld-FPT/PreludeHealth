-- +goose Up
-- modify "patients" table
ALTER TABLE "patients" ADD COLUMN "contact_kind" character varying NULL, ADD COLUMN "capacity_flagged_at" timestamptz NULL, ADD COLUMN "capacity_flag_source" character varying NULL, ADD COLUMN "capacity_flagged_by" bigint NULL, ADD CONSTRAINT "patients_accounts_capacity_flagger" FOREIGN KEY ("capacity_flagged_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- create "capacity_assessments" table
CREATE TABLE "capacity_assessments" ("id" uuid NOT NULL, "can_decide" boolean NOT NULL, "reason" character varying NOT NULL, "assessed_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "assessed_by" bigint NOT NULL, "visit_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "capacity_assessments_accounts_assessor" FOREIGN KEY ("assessed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "capacity_assessments_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "capacity_assessments_visits_visit" FOREIGN KEY ("visit_id") REFERENCES "visits" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "capacityassessment_patient_id_assessed_at" to table: "capacity_assessments"
CREATE INDEX "capacityassessment_patient_id_assessed_at" ON "capacity_assessments" ("patient_id", "assessed_at");
-- modify "representatives" table
ALTER TABLE "representatives" ADD COLUMN "kind" character varying NULL, ADD COLUMN "paper_kind" character varying NULL, ADD COLUMN "relationship" character varying NULL, ADD COLUMN "organization_name" character varying NULL, ADD COLUMN "date_of_birth" date NULL, ADD COLUMN "phone" character varying NULL, ADD COLUMN "end_reason" character varying NULL, ADD COLUMN "end_note" character varying NULL, ADD COLUMN "paper_file_id" uuid NULL, ADD COLUMN "identity_file_id" uuid NULL, ADD COLUMN "created_by" bigint NULL, ADD COLUMN "ended_by" bigint NULL, ADD CONSTRAINT "representatives_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "representatives_accounts_ender" FOREIGN KEY ("ended_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "representatives_uploads_identity_file" FOREIGN KEY ("identity_file_id") REFERENCES "uploads" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "representatives_uploads_paper_file" FOREIGN KEY ("paper_file_id") REFERENCES "uploads" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- create index "representatives_one_active" to table: "representatives"
CREATE UNIQUE INDEX "representatives_one_active" ON "representatives" ("patient_id") WHERE (ended_at IS NULL);

-- +goose Down
-- reverse: create index "representatives_one_active" to table: "representatives"
DROP INDEX "representatives_one_active";
-- reverse: modify "representatives" table
ALTER TABLE "representatives" DROP CONSTRAINT "representatives_uploads_paper_file", DROP CONSTRAINT "representatives_uploads_identity_file", DROP CONSTRAINT "representatives_accounts_ender", DROP CONSTRAINT "representatives_accounts_creator", DROP COLUMN "ended_by", DROP COLUMN "created_by", DROP COLUMN "identity_file_id", DROP COLUMN "paper_file_id", DROP COLUMN "end_note", DROP COLUMN "end_reason", DROP COLUMN "phone", DROP COLUMN "date_of_birth", DROP COLUMN "organization_name", DROP COLUMN "relationship", DROP COLUMN "paper_kind", DROP COLUMN "kind";
-- reverse: create index "capacityassessment_patient_id_assessed_at" to table: "capacity_assessments"
DROP INDEX "capacityassessment_patient_id_assessed_at";
-- reverse: create "capacity_assessments" table
DROP TABLE "capacity_assessments";
-- reverse: modify "patients" table
ALTER TABLE "patients" DROP CONSTRAINT "patients_accounts_capacity_flagger", DROP COLUMN "capacity_flagged_by", DROP COLUMN "capacity_flag_source", DROP COLUMN "capacity_flagged_at", DROP COLUMN "contact_kind";
