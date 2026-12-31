-- +goose Up
-- modify "refresh_tokens" table
ALTER TABLE "refresh_tokens" ADD COLUMN "last_active_at" timestamptz NULL;

-- +goose Down
-- reverse: modify "refresh_tokens" table
ALTER TABLE "refresh_tokens" DROP COLUMN "last_active_at";
