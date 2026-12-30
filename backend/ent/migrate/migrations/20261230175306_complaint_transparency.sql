-- +goose Up
-- modify "complaints" table
ALTER TABLE "complaints" ADD COLUMN "extended_at" timestamptz NULL, ADD COLUMN "is_reroute_reason_shared" boolean NOT NULL DEFAULT false;

-- +goose Down
-- reverse: modify "complaints" table
ALTER TABLE "complaints" DROP COLUMN "is_reroute_reason_shared", DROP COLUMN "extended_at";
