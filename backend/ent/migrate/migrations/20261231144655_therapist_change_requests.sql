-- +goose Up
-- modify "assignments" table
ALTER TABLE "assignments" ADD CONSTRAINT "assignments_change_request_rule" CHECK (((change_requested_at IS NULL) = (change_request_reason IS NULL)) AND ((change_requested_at IS NULL) = (change_requested_by IS NULL)) AND ((change_requested_at IS NULL) OR (therapist_id IS NOT NULL))), ADD COLUMN "change_requested_at" timestamptz NULL, ADD COLUMN "change_request_reason" text NULL, ADD COLUMN "change_requested_by" bigint NULL, ADD CONSTRAINT "assignments_accounts_change_requester" FOREIGN KEY ("change_requested_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;

-- +goose Down
-- reverse: modify "assignments" table
ALTER TABLE "assignments" DROP CONSTRAINT "assignments_change_request_rule";
ALTER TABLE "assignments" DROP CONSTRAINT "assignments_accounts_change_requester", DROP COLUMN "change_requested_by", DROP COLUMN "change_request_reason", DROP COLUMN "change_requested_at";
