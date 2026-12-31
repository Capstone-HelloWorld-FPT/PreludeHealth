-- +goose Up
-- create "incident_reports" table
CREATE TABLE "incident_reports" ("id" uuid NOT NULL, "occurred_at" timestamptz NOT NULL, "place" character varying NOT NULL, "description" text NOT NULL, "assessment" character varying NOT NULL, "level" character varying NOT NULL, "affected_person" character varying NULL, "affected_condition" text NOT NULL, "first_aid" text NOT NULL, "is_patient_told" boolean NOT NULL, "is_family_told" boolean NOT NULL, "witnesses" text NULL, "incident_group" character varying NULL, "cause_group" character varying NULL, "prevention" text NULL, "prevention_due_on" date NOT NULL, "prevention_recorded_at" timestamptz NULL, "prevention_reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "reported_by" bigint NOT NULL, "prevention_recorded_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "incident_reports_accounts_prevention_recorder" FOREIGN KEY ("prevention_recorded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "incident_reports_accounts_reporter" FOREIGN KEY ("reported_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "incident_reports_prevention_rule" CHECK ((prevention IS NULL) = (prevention_recorded_at IS NULL)));
-- create index "incidentreport_prevention_due_on" to table: "incident_reports"
CREATE INDEX "incidentreport_prevention_due_on" ON "incident_reports" ("prevention_due_on");
-- create index "incidentreport_reported_by" to table: "incident_reports"
CREATE INDEX "incidentreport_reported_by" ON "incident_reports" ("reported_by");

-- +goose Down
-- reverse: create index "incidentreport_reported_by" to table: "incident_reports"
DROP INDEX "incidentreport_reported_by";
-- reverse: create index "incidentreport_prevention_due_on" to table: "incident_reports"
DROP INDEX "incidentreport_prevention_due_on";
-- reverse: create "incident_reports" table
DROP TABLE "incident_reports";
