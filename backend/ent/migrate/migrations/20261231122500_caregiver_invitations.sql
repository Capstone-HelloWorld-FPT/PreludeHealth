-- +goose Up
-- modify "accounts" table
ALTER TABLE "accounts" ADD COLUMN "terms_version" character varying NULL, ADD COLUMN "terms_accepted_at" timestamptz NULL;
-- create "caregiver_invitations" table
CREATE TABLE "caregiver_invitations" ("id" uuid NOT NULL, "code_hash" character varying NOT NULL, "created_at" timestamptz NOT NULL, "expires_at" timestamptz NOT NULL, "used_at" timestamptz NULL, "patient_id" uuid NOT NULL, "invited_by" bigint NOT NULL, "used_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "caregiver_invitations_accounts_caregiver" FOREIGN KEY ("used_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_invitations_accounts_inviter" FOREIGN KEY ("invited_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "caregiver_invitations_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "caregiver_invitations_code_hash_key" to table: "caregiver_invitations"
CREATE UNIQUE INDEX "caregiver_invitations_code_hash_key" ON "caregiver_invitations" ("code_hash");
-- create index "caregiverinvitation_patient_id" to table: "caregiver_invitations"
CREATE INDEX "caregiverinvitation_patient_id" ON "caregiver_invitations" ("patient_id");

-- +goose Down
-- reverse: create index "caregiverinvitation_patient_id" to table: "caregiver_invitations"
DROP INDEX "caregiverinvitation_patient_id";
-- reverse: create index "caregiver_invitations_code_hash_key" to table: "caregiver_invitations"
DROP INDEX "caregiver_invitations_code_hash_key";
-- reverse: create "caregiver_invitations" table
DROP TABLE "caregiver_invitations";
-- reverse: modify "accounts" table
ALTER TABLE "accounts" DROP COLUMN "terms_accepted_at", DROP COLUMN "terms_version";
