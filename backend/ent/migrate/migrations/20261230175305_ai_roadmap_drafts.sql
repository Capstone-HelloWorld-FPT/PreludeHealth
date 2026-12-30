-- +goose Up
-- modify "roadmap_items" table
ALTER TABLE "roadmap_items" ADD COLUMN "ai_reason" text NULL;
-- modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" ADD COLUMN "dropped_suggestions" jsonb NULL;

-- +goose Down
-- reverse: modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" DROP COLUMN "dropped_suggestions";
-- reverse: modify "roadmap_items" table
ALTER TABLE "roadmap_items" DROP COLUMN "ai_reason";
