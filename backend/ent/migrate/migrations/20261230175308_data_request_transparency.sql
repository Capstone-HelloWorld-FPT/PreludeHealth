-- +goose Up
-- modify "data_requests" table
ALTER TABLE "data_requests" ADD COLUMN "extended_at" timestamptz NULL, ADD COLUMN "is_handler_reason_shared" boolean NOT NULL DEFAULT false;

-- +goose Down
-- reverse: modify "data_requests" table
ALTER TABLE "data_requests" DROP COLUMN "is_handler_reason_shared", DROP COLUMN "extended_at";
