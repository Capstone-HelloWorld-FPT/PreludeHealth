-- +goose Up
-- modify "alerts" table
ALTER TABLE "alerts" ADD COLUMN "source" character varying NOT NULL DEFAULT 'app';
-- modify "roadmap_citations" table
ALTER TABLE "roadmap_citations" ADD COLUMN "inactive_since" timestamptz NULL;

-- +goose Down
-- reverse: modify "roadmap_citations" table
ALTER TABLE "roadmap_citations" DROP COLUMN "inactive_since";
-- reverse: modify "alerts" table
ALTER TABLE "alerts" DROP COLUMN "source";
