-- +goose Up
-- modify "documents" table
ALTER TABLE "documents" ADD COLUMN "from_page" bigint NULL, ADD COLUMN "to_page" bigint NULL;

-- +goose Down
-- reverse: modify "documents" table
ALTER TABLE "documents" DROP COLUMN "to_page", DROP COLUMN "from_page";
