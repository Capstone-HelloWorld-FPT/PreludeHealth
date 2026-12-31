-- +goose Up
-- create "caregiver_links" table
CREATE TABLE "caregiver_links" ("id" uuid NOT NULL, "code_hash" character varying NOT NULL, "code_expires_at" timestamptz NOT NULL, "status" character varying NOT NULL DEFAULT 'invited', "end_reason" character varying NULL, "groups" jsonb NOT NULL, "ends_on" date NULL, "decided_at" timestamptz NULL, "ended_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "caregiver_id" bigint NULL, "created_by" bigint NOT NULL, "decided_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "caregiver_links_accounts_caregiver" FOREIGN KEY ("caregiver_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_links_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_links_accounts_decider" FOREIGN KEY ("decided_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_links_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "caregiver_links_code_hash_key" to table: "caregiver_links"
CREATE UNIQUE INDEX "caregiver_links_code_hash_key" ON "caregiver_links" ("code_hash");
-- create index "caregiverlink_caregiver_id" to table: "caregiver_links"
CREATE INDEX "caregiverlink_caregiver_id" ON "caregiver_links" ("caregiver_id");
-- create index "caregiverlink_patient_id" to table: "caregiver_links"
CREATE INDEX "caregiverlink_patient_id" ON "caregiver_links" ("patient_id");

-- +goose Down
-- reverse: create index "caregiverlink_patient_id" to table: "caregiver_links"
DROP INDEX "caregiverlink_patient_id";
-- reverse: create index "caregiverlink_caregiver_id" to table: "caregiver_links"
DROP INDEX "caregiverlink_caregiver_id";
-- reverse: create index "caregiver_links_code_hash_key" to table: "caregiver_links"
DROP INDEX "caregiver_links_code_hash_key";
-- reverse: create "caregiver_links" table
DROP TABLE "caregiver_links";
