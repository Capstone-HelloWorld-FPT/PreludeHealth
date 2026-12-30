-- +goose Up
-- modify "access_logs" table
ALTER TABLE "access_logs" ADD COLUMN "acting_for_id" bigint NULL;
-- modify "doctors" table
ALTER TABLE "doctors" ADD COLUMN "practising_since" date NULL, ADD COLUMN "license_expires_on" date NULL;
-- create "head_delegations" table
CREATE TABLE "head_delegations" ("id" uuid NOT NULL, "starts_at" timestamptz NOT NULL, "ends_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "revoked_at" timestamptz NULL, "reminded_days" bigint NOT NULL DEFAULT 0, "is_end_logged" boolean NOT NULL DEFAULT false, "from_account_id" bigint NOT NULL, "to_account_id" bigint NOT NULL, "role_id" bigint NOT NULL, "document_file_id" uuid NOT NULL, "approval_file_id" uuid NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "head_delegations_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "head_delegations_accounts_from_account" FOREIGN KEY ("from_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "head_delegations_accounts_to_account" FOREIGN KEY ("to_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "head_delegations_roles_role" FOREIGN KEY ("role_id") REFERENCES "roles" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "head_delegations_uploads_approval_file" FOREIGN KEY ("approval_file_id") REFERENCES "uploads" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "head_delegations_uploads_document_file" FOREIGN KEY ("document_file_id") REFERENCES "uploads" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "head_delegations_people_rule" CHECK (from_account_id <> to_account_id), CONSTRAINT "head_delegations_time_rule" CHECK (ends_at > starts_at));
-- create index "headdelegation_from_account_id_role_id" to table: "head_delegations"
CREATE INDEX "headdelegation_from_account_id_role_id" ON "head_delegations" ("from_account_id", "role_id");
-- create index "headdelegation_to_account_id" to table: "head_delegations"
CREATE INDEX "headdelegation_to_account_id" ON "head_delegations" ("to_account_id");

-- +goose Down
-- reverse: create index "headdelegation_to_account_id" to table: "head_delegations"
DROP INDEX "headdelegation_to_account_id";
-- reverse: create index "headdelegation_from_account_id_role_id" to table: "head_delegations"
DROP INDEX "headdelegation_from_account_id_role_id";
-- reverse: create "head_delegations" table
DROP TABLE "head_delegations";
-- reverse: modify "doctors" table
ALTER TABLE "doctors" DROP COLUMN "license_expires_on", DROP COLUMN "practising_since";
-- reverse: modify "access_logs" table
ALTER TABLE "access_logs" DROP COLUMN "acting_for_id";
