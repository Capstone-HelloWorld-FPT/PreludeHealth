-- +goose Up
-- modify "stage_assessments" table
ALTER TABLE "stage_assessments" ADD COLUMN "fim" bigint NULL;

-- +goose Down
-- reverse: modify "stage_assessments" table
ALTER TABLE "stage_assessments" DROP COLUMN "fim";
