-- +goose Up
-- modify "verification_codes" table
ALTER TABLE "verification_codes" ADD COLUMN "new_email" character varying NULL;

-- +goose Down
-- reverse: modify "verification_codes" table
ALTER TABLE "verification_codes" DROP COLUMN "new_email";
