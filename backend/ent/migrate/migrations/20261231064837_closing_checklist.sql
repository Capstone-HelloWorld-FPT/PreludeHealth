-- +goose Up
-- modify "episode_closures" table
ALTER TABLE "episode_closures" ADD COLUMN "checklist" jsonb NULL, ADD COLUMN "follow_up_on" date NULL;
-- modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" ADD COLUMN "continues_episode_id" uuid NULL;

-- +goose Down
-- reverse: modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" DROP COLUMN "continues_episode_id";
-- reverse: modify "episode_closures" table
ALTER TABLE "episode_closures" DROP COLUMN "follow_up_on", DROP COLUMN "checklist";
