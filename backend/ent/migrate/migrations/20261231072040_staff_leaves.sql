-- +goose Up
-- create "staff_leaves" table
CREATE TABLE "staff_leaves" ("id" uuid NOT NULL, "last_day" date NOT NULL, "note" text NULL, "suspended_at" timestamptz NULL, "completed_at" timestamptz NULL, "cancelled_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "staff_leaves_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "staff_leaves_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "staffleave_account_id" to table: "staff_leaves"
CREATE INDEX "staffleave_account_id" ON "staff_leaves" ("account_id");

-- +goose Down
-- reverse: create index "staffleave_account_id" to table: "staff_leaves"
DROP INDEX "staffleave_account_id";
-- reverse: create "staff_leaves" table
DROP TABLE "staff_leaves";
