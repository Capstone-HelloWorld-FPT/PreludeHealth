-- +goose Up
-- create "data_requests" table
CREATE TABLE "data_requests" ("id" uuid NOT NULL, "subject" character varying NOT NULL, "requester_kind" character varying NOT NULL, "requester_name" character varying NOT NULL, "channel" character varying NOT NULL, "is_identity_checked" boolean NOT NULL DEFAULT false, "kind" character varying NOT NULL, "about" character varying NOT NULL, "details" text NOT NULL, "received_on" date NOT NULL, "ack_due_on" date NOT NULL, "due_on" date NOT NULL, "needs_outside_party" boolean NOT NULL DEFAULT false, "extended_due_on" date NULL, "extension_reason" text NULL, "extension_told_via" character varying NULL, "status" character varying NOT NULL DEFAULT 'received', "handler" character varying NOT NULL, "handler_reason" text NULL, "handler_changed_at" timestamptz NULL, "plan" text NULL, "acknowledged_at" timestamptz NULL, "acknowledged_via" character varying NULL, "outcome" character varying NULL, "answer" text NULL, "kept" jsonb NULL, "erased" jsonb NULL, "answered_at" timestamptz NULL, "answered_via" character varying NULL, "ack_reminders_sent" bigint NOT NULL DEFAULT 0, "answer_reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "patient_id" uuid NULL, "account_id" bigint NULL, "requester_account_id" bigint NULL, "representative_id" uuid NULL, "handler_changed_by" bigint NULL, "acknowledged_by" bigint NULL, "answered_by" bigint NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "data_requests_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_accounts_acknowledger" FOREIGN KEY ("acknowledged_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_accounts_answerer" FOREIGN KEY ("answered_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_accounts_handler_changer" FOREIGN KEY ("handler_changed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_accounts_requester" FOREIGN KEY ("requester_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_representatives_representative" FOREIGN KEY ("representative_id") REFERENCES "representatives" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_requests_answered_rule" CHECK (((status)::text = 'answered'::text) = (answered_at IS NOT NULL)), CONSTRAINT "data_requests_subject_rule" CHECK ((((subject)::text = 'patient'::text) = (patient_id IS NOT NULL)) AND (((subject)::text = 'account'::text) = (account_id IS NOT NULL))));
-- create index "datarequest_account_id" to table: "data_requests"
CREATE INDEX "datarequest_account_id" ON "data_requests" ("account_id");
-- create index "datarequest_patient_id" to table: "data_requests"
CREATE INDEX "datarequest_patient_id" ON "data_requests" ("patient_id");
-- create index "datarequest_requester_account_id" to table: "data_requests"
CREATE INDEX "datarequest_requester_account_id" ON "data_requests" ("requester_account_id");
-- create index "datarequest_status_due_on" to table: "data_requests"
CREATE INDEX "datarequest_status_due_on" ON "data_requests" ("status", "due_on");

-- +goose Down
-- reverse: create index "datarequest_status_due_on" to table: "data_requests"
DROP INDEX "datarequest_status_due_on";
-- reverse: create index "datarequest_requester_account_id" to table: "data_requests"
DROP INDEX "datarequest_requester_account_id";
-- reverse: create index "datarequest_patient_id" to table: "data_requests"
DROP INDEX "datarequest_patient_id";
-- reverse: create index "datarequest_account_id" to table: "data_requests"
DROP INDEX "datarequest_account_id";
-- reverse: create "data_requests" table
DROP TABLE "data_requests";
