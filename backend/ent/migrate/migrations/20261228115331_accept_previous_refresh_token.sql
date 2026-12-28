-- +goose Up
-- modify "refresh_tokens" table
ALTER TABLE "refresh_tokens" ADD COLUMN "previous_token_hash" character varying NULL;
-- create index "refresh_tokens_previous_token_hash_key" to table: "refresh_tokens"
CREATE UNIQUE INDEX "refresh_tokens_previous_token_hash_key" ON "refresh_tokens" ("previous_token_hash");

-- +goose Down
-- reverse: create index "refresh_tokens_previous_token_hash_key" to table: "refresh_tokens"
DROP INDEX "refresh_tokens_previous_token_hash_key";
-- reverse: modify "refresh_tokens" table
ALTER TABLE "refresh_tokens" DROP COLUMN "previous_token_hash";
