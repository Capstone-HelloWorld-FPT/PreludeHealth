-- +goose Up
-- modify "documents" table
ALTER TABLE "documents" ADD COLUMN "batch_ids" jsonb NULL;

-- +goose Down
-- reverse: modify "documents" table
ALTER TABLE "documents" DROP COLUMN "batch_ids";
