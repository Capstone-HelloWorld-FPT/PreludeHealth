-- +goose Up
-- modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" ADD COLUMN "clinic_asked_at" timestamptz NULL;

-- +goose Down
-- reverse: modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" DROP COLUMN "clinic_asked_at";
