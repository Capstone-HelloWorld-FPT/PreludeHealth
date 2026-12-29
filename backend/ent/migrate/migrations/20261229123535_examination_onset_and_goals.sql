-- +goose Up
-- modify "clinical_records" table
ALTER TABLE "clinical_records" ADD COLUMN "onset_hour_unknown" boolean NOT NULL DEFAULT false;
-- modify "stage_assessments" table
ALTER TABLE "stage_assessments" ADD COLUMN "proposed_time_stage" character varying NULL, ADD COLUMN "proposed_time_stage_reason" text NULL, ADD COLUMN "time_stage_status" character varying NULL, ADD COLUMN "time_stage_decision_note" text NULL, ADD COLUMN "time_stage_proposed_by" bigint NULL, ADD COLUMN "time_stage_decided_by" bigint NULL, ADD CONSTRAINT "stage_assessments_accounts_time_stage_decider" FOREIGN KEY ("time_stage_decided_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "stage_assessments_accounts_time_stage_proposer" FOREIGN KEY ("time_stage_proposed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- create "treatment_goals" table
CREATE TABLE "treatment_goals" ("id" uuid NOT NULL, "version_no" bigint NOT NULL, "status" character varying NOT NULL, "patient_wish" text NOT NULL, "goals" jsonb NOT NULL, "recorded_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "treatment_goals_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "treatment_goals_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "treatmentgoals_episode_id_version_no" to table: "treatment_goals"
CREATE UNIQUE INDEX "treatmentgoals_episode_id_version_no" ON "treatment_goals" ("episode_id", "version_no");

-- +goose Down
-- reverse: create index "treatmentgoals_episode_id_version_no" to table: "treatment_goals"
DROP INDEX "treatmentgoals_episode_id_version_no";
-- reverse: create "treatment_goals" table
DROP TABLE "treatment_goals";
-- reverse: modify "stage_assessments" table
ALTER TABLE "stage_assessments" DROP CONSTRAINT "stage_assessments_accounts_time_stage_proposer", DROP CONSTRAINT "stage_assessments_accounts_time_stage_decider", DROP COLUMN "time_stage_decided_by", DROP COLUMN "time_stage_proposed_by", DROP COLUMN "time_stage_decision_note", DROP COLUMN "time_stage_status", DROP COLUMN "proposed_time_stage_reason", DROP COLUMN "proposed_time_stage";
-- reverse: modify "clinical_records" table
ALTER TABLE "clinical_records" DROP COLUMN "onset_hour_unknown";
