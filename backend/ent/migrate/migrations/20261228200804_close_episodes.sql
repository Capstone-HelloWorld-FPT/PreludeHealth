-- +goose Up
-- modify "alerts" table
ALTER TABLE "alerts" ADD COLUMN "escalated_at" timestamptz NULL;
-- modify "call_tasks" table
ALTER TABLE "call_tasks" ADD COLUMN "outcome" character varying NULL;
-- modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" ADD COLUMN "closed_at" timestamptz NULL;
-- create "episode_closures" table
CREATE TABLE "episode_closures" ("id" uuid NOT NULL, "reason" character varying NOT NULL, "status" character varying NOT NULL DEFAULT 'pending', "summary" text NOT NULL, "is_commitment_signed" boolean NOT NULL DEFAULT false, "due_on" date NULL, "is_due_told" boolean NOT NULL DEFAULT false, "created_at" timestamptz NOT NULL, "decision_note" text NULL, "decided_at" timestamptz NULL, "episode_id" uuid NOT NULL, "requested_by" bigint NOT NULL, "decided_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "episode_closures_accounts_decider" FOREIGN KEY ("decided_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "episode_closures_accounts_requester" FOREIGN KEY ("requested_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "episode_closures_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "episode_closures_one_open" to table: "episode_closures"
CREATE UNIQUE INDEX "episode_closures_one_open" ON "episode_closures" ("episode_id") WHERE (((status)::text = 'pending'::text) OR ((status)::text = 'approved'::text));

-- +goose Down
-- reverse: create index "episode_closures_one_open" to table: "episode_closures"
DROP INDEX "episode_closures_one_open";
-- reverse: create "episode_closures" table
DROP TABLE "episode_closures";
-- reverse: modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" DROP COLUMN "closed_at";
-- reverse: modify "call_tasks" table
ALTER TABLE "call_tasks" DROP COLUMN "outcome";
-- reverse: modify "alerts" table
ALTER TABLE "alerts" DROP COLUMN "escalated_at";
