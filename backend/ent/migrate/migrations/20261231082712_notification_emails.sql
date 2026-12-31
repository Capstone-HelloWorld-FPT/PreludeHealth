-- +goose Up
-- modify "notifications" table
ALTER TABLE "notifications" ADD COLUMN "emailed_at" timestamptz NULL;
-- Nobody wants an email about what happened before notices were emailed.
UPDATE "notifications" SET "emailed_at" = "created_at";
-- create index "notifications_not_emailed" to table: "notifications"
CREATE INDEX "notifications_not_emailed" ON "notifications" ("created_at") WHERE (emailed_at IS NULL);

-- +goose Down
-- reverse: create index "notifications_not_emailed" to table: "notifications"
DROP INDEX "notifications_not_emailed";
-- reverse: modify "notifications" table
ALTER TABLE "notifications" DROP COLUMN "emailed_at";
