-- +goose Up
-- modify "complaints" table
ALTER TABLE "complaints" ADD COLUMN "wanted_via" character varying NULL, ADD COLUMN "wanted_contact" character varying NULL, ADD COLUMN "other_via_reason" text NULL;

-- +goose Down
-- reverse: modify "complaints" table
ALTER TABLE "complaints" DROP COLUMN "other_via_reason", DROP COLUMN "wanted_contact", DROP COLUMN "wanted_via";
