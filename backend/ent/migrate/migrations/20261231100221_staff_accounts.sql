-- +goose Up
-- modify "accounts" table
ALTER TABLE "accounts" ADD COLUMN "work_locked_at" timestamptz NULL;
-- create index "verificationcode_code_hash" to table: "verification_codes"
CREATE INDEX "verificationcode_code_hash" ON "verification_codes" ("code_hash");

-- +goose Down
-- reverse: create index "verificationcode_code_hash" to table: "verification_codes"
DROP INDEX "verificationcode_code_hash";
-- reverse: modify "accounts" table
ALTER TABLE "accounts" DROP COLUMN "work_locked_at";
