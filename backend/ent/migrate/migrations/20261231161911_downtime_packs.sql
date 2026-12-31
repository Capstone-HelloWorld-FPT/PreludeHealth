-- +goose Up
-- create "downtime_packs" table
CREATE TABLE "downtime_packs" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "day" date NOT NULL, "patient_ids" jsonb NOT NULL, "openings" jsonb NOT NULL, "created_at" timestamptz NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "downtime_packs_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);

-- +goose Down
-- reverse: create "downtime_packs" table
DROP TABLE "downtime_packs";
