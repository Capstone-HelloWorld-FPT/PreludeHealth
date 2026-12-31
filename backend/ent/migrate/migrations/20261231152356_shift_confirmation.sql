-- +goose Up
-- modify "shifts" table
ALTER TABLE "shifts" ADD COLUMN "confirmed_at" timestamptz NULL, ADD COLUMN "no_conflict_at" timestamptz NULL;
-- every shift so far was in use from the moment it was added
UPDATE "shifts" SET "confirmed_at" = "created_at";
-- create "availabilities" table
CREATE TABLE "availabilities" ("id" uuid NOT NULL, "starts_at" timestamptz NOT NULL, "ends_at" timestamptz NOT NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "availabilities_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "availabilities_time_rule" CHECK (ends_at > starts_at));
-- create index "availability_account_id_starts_at" to table: "availabilities"
CREATE INDEX "availability_account_id_starts_at" ON "availabilities" ("account_id", "starts_at");
-- create index "availability_starts_at" to table: "availabilities"
CREATE INDEX "availability_starts_at" ON "availabilities" ("starts_at");

-- +goose Down
-- reverse: create index "availability_starts_at" to table: "availabilities"
DROP INDEX "availability_starts_at";
-- reverse: create index "availability_account_id_starts_at" to table: "availabilities"
DROP INDEX "availability_account_id_starts_at";
-- reverse: create "availabilities" table
DROP TABLE "availabilities";
-- reverse: modify "shifts" table
ALTER TABLE "shifts" DROP COLUMN "no_conflict_at", DROP COLUMN "confirmed_at";
