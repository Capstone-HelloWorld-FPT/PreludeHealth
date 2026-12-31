-- +goose Up
-- create "account_violations" table
CREATE TABLE "account_violations" ("id" uuid NOT NULL, "category" character varying NOT NULL, "outcome" character varying NOT NULL, "reason" text NOT NULL, "evidence" text NOT NULL, "created_at" timestamptz NOT NULL, "emailed_at" timestamptz NULL, "unlock_ground" character varying NULL, "unlock_note" text NULL, "unlocked_at" timestamptz NULL, "account_id" bigint NOT NULL, "recorded_by" bigint NOT NULL, "unlocked_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "account_violations_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "account_violations_accounts_recorder" FOREIGN KEY ("recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "account_violations_accounts_unlocker" FOREIGN KEY ("unlocked_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "account_violations_unlock_rule" CHECK (((unlocked_at IS NULL) = (unlock_ground IS NULL)) AND ((unlocked_at IS NULL) = (unlock_note IS NULL)) AND ((unlocked_at IS NULL) = (unlocked_by IS NULL)) AND ((unlocked_at IS NULL) OR ((outcome)::text = 'locked'::text))));
-- create index "accountviolation_account_id" to table: "account_violations"
CREATE INDEX "accountviolation_account_id" ON "account_violations" ("account_id");

-- +goose Down
-- reverse: create index "accountviolation_account_id" to table: "account_violations"
DROP INDEX "accountviolation_account_id";
-- reverse: create "account_violations" table
DROP TABLE "account_violations";
