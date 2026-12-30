-- +goose Up
-- modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" ADD COLUMN "name" text NULL;
-- modify "clinical_records" table
ALTER TABLE "clinical_records" ADD COLUMN "is_view_tracked" boolean NOT NULL DEFAULT false;
-- create "examination_views" table
CREATE TABLE "examination_views" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, "clinical_record_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "examination_views_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "examination_views_clinical_records_clinical_record" FOREIGN KEY ("clinical_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "examinationview_account_id_clinical_record_id" to table: "examination_views"
CREATE UNIQUE INDEX "examinationview_account_id_clinical_record_id" ON "examination_views" ("account_id", "clinical_record_id");

-- +goose Down
-- reverse: create index "examinationview_account_id_clinical_record_id" to table: "examination_views"
DROP INDEX "examinationview_account_id_clinical_record_id";
-- reverse: create "examination_views" table
DROP TABLE "examination_views";
-- reverse: modify "clinical_records" table
ALTER TABLE "clinical_records" DROP COLUMN "is_view_tracked";
-- reverse: modify "roadmap_versions" table
ALTER TABLE "roadmap_versions" DROP COLUMN "name";
