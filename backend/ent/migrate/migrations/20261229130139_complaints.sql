-- +goose Up
-- create "complaints" table
CREATE TABLE "complaints" ("id" uuid NOT NULL, "channel" character varying NOT NULL, "sender_name" character varying NOT NULL, "sender_phone" character varying NULL, "category" character varying NOT NULL, "is_about_head" boolean NOT NULL DEFAULT false, "content" text NOT NULL, "received_on" date NOT NULL, "ack_due_on" date NOT NULL, "answer_due_on" date NOT NULL, "extended_due_on" date NULL, "extension_reason" text NULL, "extension_told_via" character varying NULL, "status" character varying NOT NULL DEFAULT 'received', "acknowledged_at" timestamptz NULL, "acknowledged_via" character varying NULL, "answer" text NULL, "answered_at" timestamptz NULL, "answered_via" character varying NULL, "reroute_reason" text NULL, "rerouted_at" timestamptz NULL, "ack_reminders_sent" bigint NOT NULL DEFAULT 0, "answer_reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "sender_account_id" bigint NULL, "patient_id" uuid NULL, "acknowledged_by" bigint NULL, "answered_by" bigint NULL, "rerouted_by" bigint NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "complaints_accounts_acknowledger" FOREIGN KEY ("acknowledged_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "complaints_accounts_answerer" FOREIGN KEY ("answered_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "complaints_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "complaints_accounts_rerouter" FOREIGN KEY ("rerouted_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "complaints_accounts_sender" FOREIGN KEY ("sender_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "complaints_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "complaints_answered_rule" CHECK (((status)::text = 'answered'::text) = (answered_at IS NOT NULL)));
-- create index "complaint_patient_id" to table: "complaints"
CREATE INDEX "complaint_patient_id" ON "complaints" ("patient_id");
-- create index "complaint_sender_account_id" to table: "complaints"
CREATE INDEX "complaint_sender_account_id" ON "complaints" ("sender_account_id");
-- create index "complaint_status_answer_due_on" to table: "complaints"
CREATE INDEX "complaint_status_answer_due_on" ON "complaints" ("status", "answer_due_on");

-- +goose Down
-- reverse: create index "complaint_status_answer_due_on" to table: "complaints"
DROP INDEX "complaint_status_answer_due_on";
-- reverse: create index "complaint_sender_account_id" to table: "complaints"
DROP INDEX "complaint_sender_account_id";
-- reverse: create index "complaint_patient_id" to table: "complaints"
DROP INDEX "complaint_patient_id";
-- reverse: create "complaints" table
DROP TABLE "complaints";
