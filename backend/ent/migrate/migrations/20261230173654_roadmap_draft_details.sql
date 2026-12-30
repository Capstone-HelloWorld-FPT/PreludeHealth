-- +goose Up
-- modify "roadmap_items" table
ALTER TABLE "roadmap_items" ADD COLUMN "is_self_checked" boolean NOT NULL DEFAULT false;
-- modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" ADD COLUMN "exercise_groups" jsonb NULL, ADD COLUMN "waiting_since" timestamptz NULL;

-- +goose Down
-- reverse: modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" DROP COLUMN "waiting_since", DROP COLUMN "exercise_groups";
-- reverse: modify "roadmap_items" table
ALTER TABLE "roadmap_items" DROP COLUMN "is_self_checked";
