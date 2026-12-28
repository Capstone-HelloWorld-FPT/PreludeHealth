-- +goose Up
-- modify "access_logs" table
ALTER TABLE "access_logs" ADD COLUMN "actor_role" character varying NULL, ADD COLUMN "patient_id" uuid NULL, ADD COLUMN "episode_id" uuid NULL;
-- create index "accesslog_patient_id" to table: "access_logs"
CREATE INDEX "accesslog_patient_id" ON "access_logs" ("patient_id");
-- create "patients" table
CREATE TABLE "patients" ("id" uuid NOT NULL, "first_name" character varying NOT NULL, "middle_name" character varying NULL, "last_name" character varying NOT NULL, "date_of_birth" date NULL, "contact_name" character varying NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "patients_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "patients_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create "treatment_episodes" table
CREATE TABLE "treatment_episodes" ("id" uuid NOT NULL, "condition_code" character varying NOT NULL, "status" character varying NOT NULL DEFAULT 'admitted', "admitted_at" timestamptz NOT NULL, "hospitalized_at" timestamptz NULL, "patient_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "treatment_episodes_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "treatmentepisode_patient_id" to table: "treatment_episodes"
CREATE INDEX "treatmentepisode_patient_id" ON "treatment_episodes" ("patient_id");
-- create "visits" table
CREATE TABLE "visits" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "status" character varying NOT NULL, "shift_id" uuid NULL, "starts_at" timestamptz NULL, "ends_at" timestamptz NULL, "planned_week" date NULL, "due_from" date NULL, "due_until" date NULL, "tolerance_days" bigint NULL, "patient_choice" character varying NULL, "checked_in_at" timestamptz NULL, "cancel_reason" character varying NULL, "cancel_note" text NULL, "cancelled_at" timestamptz NULL, "plan_alerted_at" timestamptz NULL, "patient_id" uuid NOT NULL, "episode_id" uuid NULL, "doctor_id" bigint NOT NULL, "covering_doctor_id" bigint NULL, "cancelled_by" bigint NULL, "created_by" bigint NOT NULL, "replaces_visit_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "visits_accounts_canceller" FOREIGN KEY ("cancelled_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "visits_accounts_covering_doctor" FOREIGN KEY ("covering_doctor_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "visits_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "visits_accounts_doctor" FOREIGN KEY ("doctor_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "visits_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "visits_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "visits_visits_replaced_by" FOREIGN KEY ("replaces_visit_id") REFERENCES "visits" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "visit_episode_id" to table: "visits"
CREATE INDEX "visit_episode_id" ON "visits" ("episode_id");
-- create index "visit_patient_id" to table: "visits"
CREATE INDEX "visit_patient_id" ON "visits" ("patient_id");
-- create index "visit_shift_id" to table: "visits"
CREATE INDEX "visit_shift_id" ON "visits" ("shift_id");
-- create index "visit_starts_at" to table: "visits"
CREATE INDEX "visit_starts_at" ON "visits" ("starts_at");
-- create index "visits_replaces_visit_id_key" to table: "visits"
CREATE UNIQUE INDEX "visits_replaces_visit_id_key" ON "visits" ("replaces_visit_id");
-- create "clinical_records" table
CREATE TABLE "clinical_records" ("id" uuid NOT NULL, "version_no" bigint NOT NULL, "diagnosis" text NOT NULL, "is_stroke" boolean NOT NULL DEFAULT false, "stroke_type" character varying NULL, "affected_side" character varying NULL, "onset_at" timestamptz NULL, "onset_estimated" boolean NOT NULL DEFAULT false, "is_new_stroke_suspected" boolean NOT NULL DEFAULT false, "medical_history" text NULL, "is_outpatient_fit" boolean NULL, "outpatient_fit_reason" text NULL, "comorbidities" jsonb NOT NULL, "current_medicines" jsonb NOT NULL, "discharge_paper_file_id" uuid NULL, "discharge_paper_issuer" character varying NULL, "discharge_paper_date" date NULL, "discharge_paper_missing_reason" text NULL, "recorded_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "visit_id" uuid NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "clinical_records_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "clinical_records_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "clinical_records_visits_visit" FOREIGN KEY ("visit_id") REFERENCES "visits" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "clinicalrecord_episode_id_version_no" to table: "clinical_records"
CREATE UNIQUE INDEX "clinicalrecord_episode_id_version_no" ON "clinical_records" ("episode_id", "version_no");
-- create "roadmap_versions" table
CREATE TABLE "roadmap_versions" ("id" uuid NOT NULL, "version_no" bigint NOT NULL, "status" character varying NOT NULL DEFAULT 'draft', "source" character varying NOT NULL DEFAULT 'doctor', "rejection_reason" text NULL, "approved_at" timestamptz NULL, "paused_at" timestamptz NULL, "pause_reason" text NULL, "needs_review_at" timestamptz NULL, "review_reason" text NULL, "review_note" text NULL, "reviewed_at" timestamptz NULL, "reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "clinical_record_id" uuid NOT NULL, "paused_by_record_id" uuid NULL, "created_by" bigint NULL, "approved_by" bigint NULL, "based_on_version_id" uuid NULL, "consent_root_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "roadmap_versions_accounts_approver" FOREIGN KEY ("approved_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_versions_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_versions_clinical_records_clinical_record" FOREIGN KEY ("clinical_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_versions_clinical_records_pausing_record" FOREIGN KEY ("paused_by_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_versions_roadmap_versions_covered_versions" FOREIGN KEY ("consent_root_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_versions_roadmap_versions_later_versions" FOREIGN KEY ("based_on_version_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_versions_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "roadmap_versions_one_approved" to table: "roadmap_versions"
CREATE UNIQUE INDEX "roadmap_versions_one_approved" ON "roadmap_versions" ("episode_id") WHERE ((status)::text = 'approved'::text);
-- create index "roadmapversion_consent_root_id" to table: "roadmap_versions"
CREATE INDEX "roadmapversion_consent_root_id" ON "roadmap_versions" ("consent_root_id");
-- create index "roadmapversion_episode_id_version_no" to table: "roadmap_versions"
CREATE UNIQUE INDEX "roadmapversion_episode_id_version_no" ON "roadmap_versions" ("episode_id", "version_no");
-- create "therapy_orders" table
CREATE TABLE "therapy_orders" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "skill" character varying NOT NULL, "session_count" bigint NULL, "status" character varying NOT NULL DEFAULT 'waiting', "ended_at" timestamptz NULL, "waiting_reminded_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "doctor_id" bigint NOT NULL, "roadmap_version_id" uuid NULL, "preferred_therapist_id" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "therapy_orders_accounts_doctor" FOREIGN KEY ("doctor_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_orders_accounts_preferred_therapist" FOREIGN KEY ("preferred_therapist_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_orders_roadmap_versions_roadmap_version" FOREIGN KEY ("roadmap_version_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_orders_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "therapyorder_episode_id_created_at" to table: "therapy_orders"
CREATE INDEX "therapyorder_episode_id_created_at" ON "therapy_orders" ("episode_id", "created_at");
-- create "assignments" table
CREATE TABLE "assignments" ("id" uuid NOT NULL, "skill" character varying NULL, "is_assessment_only" boolean NOT NULL DEFAULT false, "handover_note" text NULL, "started_at" timestamptz NOT NULL, "ended_at" timestamptz NULL, "end_reason" text NULL, "episode_id" uuid NOT NULL, "doctor_id" bigint NULL, "therapist_id" bigint NULL, "order_id" uuid NULL, "created_by" bigint NOT NULL, "approved_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "assignments_accounts_approver" FOREIGN KEY ("approved_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "assignments_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "assignments_accounts_doctor" FOREIGN KEY ("doctor_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "assignments_accounts_therapist" FOREIGN KEY ("therapist_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "assignments_therapy_orders_order" FOREIGN KEY ("order_id") REFERENCES "therapy_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "assignments_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "assignments_one_assignee_rule" CHECK ((doctor_id IS NULL) <> (therapist_id IS NULL)), CONSTRAINT "assignments_skill_rule" CHECK ((therapist_id IS NULL) = (skill IS NULL)));
-- create index "assignment_doctor_id" to table: "assignments"
CREATE INDEX "assignment_doctor_id" ON "assignments" ("doctor_id");
-- create index "assignment_episode_id" to table: "assignments"
CREATE INDEX "assignment_episode_id" ON "assignments" ("episode_id");
-- create index "assignment_therapist_id" to table: "assignments"
CREATE INDEX "assignment_therapist_id" ON "assignments" ("therapist_id");
-- create index "assignments_one_main_doctor" to table: "assignments"
CREATE UNIQUE INDEX "assignments_one_main_doctor" ON "assignments" ("episode_id") WHERE ((ended_at IS NULL) AND (doctor_id IS NOT NULL));
-- create index "assignments_one_therapist_per_skill" to table: "assignments"
CREATE UNIQUE INDEX "assignments_one_therapist_per_skill" ON "assignments" ("episode_id", "skill") WHERE ((ended_at IS NULL) AND (therapist_id IS NOT NULL) AND (NOT is_assessment_only));
-- create "therapy_sessions" table
CREATE TABLE "therapy_sessions" ("id" uuid NOT NULL, "status" character varying NOT NULL DEFAULT 'booked', "is_assessment_only" boolean NOT NULL DEFAULT false, "shift_id" uuid NOT NULL, "starts_at" timestamptz NOT NULL, "ends_at" timestamptz NOT NULL, "cancel_reason" character varying NULL, "cancel_note" text NULL, "cancelled_at" timestamptz NULL, "episode_id" uuid NOT NULL, "order_id" uuid NOT NULL, "therapist_id" bigint NOT NULL, "covering_therapist_id" bigint NULL, "cancelled_by" bigint NULL, "created_by" bigint NOT NULL, "replaces_session_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "therapy_sessions_accounts_canceller" FOREIGN KEY ("cancelled_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_sessions_accounts_covering_therapist" FOREIGN KEY ("covering_therapist_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_sessions_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_sessions_accounts_therapist" FOREIGN KEY ("therapist_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_sessions_therapy_orders_order" FOREIGN KEY ("order_id") REFERENCES "therapy_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_sessions_therapy_sessions_replaced_by" FOREIGN KEY ("replaces_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "therapy_sessions_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "therapy_sessions_replaces_session_id_key" to table: "therapy_sessions"
CREATE UNIQUE INDEX "therapy_sessions_replaces_session_id_key" ON "therapy_sessions" ("replaces_session_id");
-- create index "therapysession_episode_id_starts_at" to table: "therapy_sessions"
CREATE INDEX "therapysession_episode_id_starts_at" ON "therapy_sessions" ("episode_id", "starts_at");
-- create index "therapysession_shift_id" to table: "therapy_sessions"
CREATE INDEX "therapysession_shift_id" ON "therapy_sessions" ("shift_id");
-- create "call_tasks" table
CREATE TABLE "call_tasks" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "result" text NULL, "done_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "episode_id" uuid NULL, "visit_id" uuid NULL, "therapy_session_id" uuid NULL, "done_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "call_tasks_accounts_finisher" FOREIGN KEY ("done_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "call_tasks_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "call_tasks_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "call_tasks_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "call_tasks_visits_visit" FOREIGN KEY ("visit_id") REFERENCES "visits" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "call_tasks_one_open_per_session" to table: "call_tasks"
CREATE UNIQUE INDEX "call_tasks_one_open_per_session" ON "call_tasks" ("therapy_session_id", "kind") WHERE ((done_at IS NULL) AND (therapy_session_id IS NOT NULL));
-- create index "call_tasks_one_open_per_visit" to table: "call_tasks"
CREATE UNIQUE INDEX "call_tasks_one_open_per_visit" ON "call_tasks" ("visit_id", "kind") WHERE ((done_at IS NULL) AND (visit_id IS NOT NULL));
-- create index "calltask_created_at" to table: "call_tasks"
CREATE INDEX "calltask_created_at" ON "call_tasks" ("created_at");
-- create "client_requests" table
CREATE TABLE "client_requests" ("id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY, "client_key" uuid NOT NULL, "action" character varying NOT NULL, "outcome_id" uuid NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "client_requests_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- create index "clientrequest_account_id_client_key" to table: "client_requests"
CREATE UNIQUE INDEX "clientrequest_account_id_client_key" ON "client_requests" ("account_id", "client_key");
-- create "clinic_settings" table
CREATE TABLE "clinic_settings" ("id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY, "key" character varying NOT NULL, "version_no" bigint NOT NULL, "value" jsonb NOT NULL, "reason" character varying NULL, "created_at" timestamptz NOT NULL, "changed_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "clinic_settings_accounts_changer" FOREIGN KEY ("changed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "clinicsetting_key_version_no" to table: "clinic_settings"
CREATE UNIQUE INDEX "clinicsetting_key_version_no" ON "clinic_settings" ("key", "version_no");
-- create "clinical_findings" table
CREATE TABLE "clinical_findings" ("id" uuid NOT NULL, "factor_code" character varying NOT NULL, "body_region" character varying NULL, "value" character varying NOT NULL, "grade" bigint NULL, "examined_on" date NOT NULL, "clinical_record_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "clinical_findings_clinical_records_clinical_record" FOREIGN KEY ("clinical_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "clinicalfinding_clinical_record_id" to table: "clinical_findings"
CREATE INDEX "clinicalfinding_clinical_record_id" ON "clinical_findings" ("clinical_record_id");
-- create "data_breaches" table
CREATE TABLE "data_breaches" ("id" uuid NOT NULL, "detected_at" timestamptz NOT NULL, "is_attack" boolean NOT NULL DEFAULT false, "data_kinds" text NOT NULL, "affected_count" bigint NULL, "consequences" text NULL, "actions_taken" text NULL, "breach_level" text NULL, "concluded_at" timestamptz NULL, "attack_reported_at" timestamptz NULL, "authority_notified_at" timestamptz NULL, "patients_notified_at" timestamptz NULL, "resolved_at" timestamptz NULL, "attack_reminders_sent" bigint NOT NULL DEFAULT 0, "authority_reminders_sent" bigint NOT NULL DEFAULT 0, "patient_reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "reported_by" bigint NOT NULL, "concluded_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "data_breaches_accounts_concluder" FOREIGN KEY ("concluded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "data_breaches_accounts_reporter" FOREIGN KEY ("reported_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create "doctor_changes" table
CREATE TABLE "doctor_changes" ("id" uuid NOT NULL, "reason" text NOT NULL, "status" character varying NOT NULL DEFAULT 'pending', "handover_note" text NULL, "decision_reason" text NULL, "decided_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "from_account_id" bigint NOT NULL, "to_account_id" bigint NOT NULL, "requested_by" bigint NOT NULL, "handover_by" bigint NULL, "decided_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "doctor_changes_accounts_decider" FOREIGN KEY ("decided_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "doctor_changes_accounts_from_account" FOREIGN KEY ("from_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "doctor_changes_accounts_handover_writer" FOREIGN KEY ("handover_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "doctor_changes_accounts_requester" FOREIGN KEY ("requested_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "doctor_changes_accounts_to_account" FOREIGN KEY ("to_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "doctor_changes_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "doctor_changes_one_pending" to table: "doctor_changes"
CREATE UNIQUE INDEX "doctor_changes_one_pending" ON "doctor_changes" ("episode_id") WHERE ((status)::text = 'pending'::text);
-- create index "doctorchange_created_at" to table: "doctor_changes"
CREATE INDEX "doctorchange_created_at" ON "doctor_changes" ("created_at");
-- create "doctors" table
CREATE TABLE "doctors" ("id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY, "max_patients" bigint NOT NULL DEFAULT 0, "account_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "doctors_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- create "techniques" table
CREATE TABLE "techniques" ("id" uuid NOT NULL, "code" character varying NOT NULL, "name" character varying NOT NULL, "skill" character varying NOT NULL, "is_active" boolean NOT NULL DEFAULT true, "guideline_chunk_id" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "techniques_guideline_chunks_source" FOREIGN KEY ("guideline_chunk_id") REFERENCES "guideline_chunks" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "techniques_code_key" to table: "techniques"
CREATE UNIQUE INDEX "techniques_code_key" ON "techniques" ("code");
-- create "roadmap_items" table
CREATE TABLE "roadmap_items" ("id" uuid NOT NULL, "title" character varying NOT NULL, "position" bigint NOT NULL, "change" character varying NOT NULL DEFAULT 'new', "origin" character varying NOT NULL DEFAULT 'doctor', "dose" text NULL, "frequency" character varying NULL, "stop_signs" text NULL, "fit_group" character varying NULL, "group_reason" text NULL, "safety_note" text NULL, "is_home" boolean NOT NULL DEFAULT false, "home_days" jsonb NOT NULL, "home_times_per_day" bigint NULL, "home_support" text NULL, "home_stop_when" text NULL, "roadmap_version_id" uuid NOT NULL, "technique_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "roadmap_items_roadmap_versions_roadmap_version" FOREIGN KEY ("roadmap_version_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_items_techniques_technique" FOREIGN KEY ("technique_id") REFERENCES "techniques" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "roadmapitem_roadmap_version_id_technique_id" to table: "roadmap_items"
CREATE UNIQUE INDEX "roadmapitem_roadmap_version_id_technique_id" ON "roadmap_items" ("roadmap_version_id", "technique_id");
-- create "exercise_locks" table
CREATE TABLE "exercise_locks" ("id" uuid NOT NULL, "reason" character varying NOT NULL, "is_home_only" boolean NOT NULL DEFAULT false, "locked_at" timestamptz NOT NULL, "unlocked_at" timestamptz NULL, "patient_id" uuid NOT NULL, "roadmap_item_id" uuid NOT NULL, "clinical_record_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "exercise_locks_clinical_records_clinical_record" FOREIGN KEY ("clinical_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_locks_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_locks_roadmap_items_roadmap_item" FOREIGN KEY ("roadmap_item_id") REFERENCES "roadmap_items" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "exercise_locks_one_per_reason" to table: "exercise_locks"
CREATE UNIQUE INDEX "exercise_locks_one_per_reason" ON "exercise_locks" ("roadmap_item_id", "reason") WHERE ((unlocked_at IS NULL) AND (clinical_record_id IS NOT NULL));
-- create index "exerciselock_roadmap_item_id" to table: "exercise_locks"
CREATE INDEX "exerciselock_roadmap_item_id" ON "exercise_locks" ("roadmap_item_id");
-- create "notifications" table
CREATE TABLE "notifications" ("id" uuid NOT NULL, "type" character varying NOT NULL, "title" character varying NOT NULL, "body" text NOT NULL, "read_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "account_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "notifications_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- create index "notification_account_id_created_at" to table: "notifications"
CREATE INDEX "notification_account_id_created_at" ON "notifications" ("account_id", "created_at");
-- create "stage_assessments" table
CREATE TABLE "stage_assessments" ("id" uuid NOT NULL, "nihss" bigint NULL, "mrs" bigint NULL, "barthel" bigint NULL, "time_stage" character varying NULL, "time_stage_source" character varying NULL, "override_reason" text NULL, "clinical_stage" character varying NULL, "clinical_stage_status" character varying NULL, "clinical_stage_note" text NULL, "recorded_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "clinical_record_id" uuid NULL, "order_id" uuid NULL, "confirmed_by" bigint NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "stage_assessments_accounts_confirmer" FOREIGN KEY ("confirmed_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "stage_assessments_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "stage_assessments_clinical_records_clinical_record" FOREIGN KEY ("clinical_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "stage_assessments_therapy_orders_order" FOREIGN KEY ("order_id") REFERENCES "therapy_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "stage_assessments_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "stageassessment_clinical_record_id" to table: "stage_assessments"
CREATE INDEX "stageassessment_clinical_record_id" ON "stage_assessments" ("clinical_record_id");
-- create index "stageassessment_episode_id_recorded_at" to table: "stage_assessments"
CREATE INDEX "stageassessment_episode_id_recorded_at" ON "stage_assessments" ("episode_id", "recorded_at");
-- create "proposals" table
CREATE TABLE "proposals" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "target_stage" character varying NULL, "changes" jsonb NULL, "reason" text NOT NULL, "status" character varying NOT NULL DEFAULT 'pending', "decision_reason" text NULL, "decided_at" timestamptz NULL, "reminders_sent" bigint NOT NULL DEFAULT 0, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "therapist_id" bigint NOT NULL, "doctor_id" bigint NOT NULL, "roadmap_version_id" uuid NULL, "assessment_id" uuid NULL, "therapy_session_id" uuid NULL, "clinical_record_id" uuid NULL, "draft_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "proposals_accounts_doctor" FOREIGN KEY ("doctor_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_accounts_therapist" FOREIGN KEY ("therapist_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_clinical_records_clinical_record" FOREIGN KEY ("clinical_record_id") REFERENCES "clinical_records" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_roadmap_versions_draft" FOREIGN KEY ("draft_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_roadmap_versions_roadmap_version" FOREIGN KEY ("roadmap_version_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_stage_assessments_assessment" FOREIGN KEY ("assessment_id") REFERENCES "stage_assessments" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_therapy_sessions_therapy_session" FOREIGN KEY ("therapy_session_id") REFERENCES "therapy_sessions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "proposals_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "proposal_episode_id_created_at" to table: "proposals"
CREATE INDEX "proposal_episode_id_created_at" ON "proposals" ("episode_id", "created_at");
-- create index "proposals_one_pending" to table: "proposals"
CREATE UNIQUE INDEX "proposals_one_pending" ON "proposals" ("episode_id", "kind") WHERE ((status)::text = 'pending'::text);
-- create "representatives" table
CREATE TABLE "representatives" ("id" uuid NOT NULL, "full_name" character varying NOT NULL, "ended_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "account_id" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "representatives_accounts_account" FOREIGN KEY ("account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "representatives_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "representative_patient_id" to table: "representatives"
CREATE INDEX "representative_patient_id" ON "representatives" ("patient_id");
-- create "roadmap_citations" table
CREATE TABLE "roadmap_citations" ("id" uuid NOT NULL, "quote" text NOT NULL, "page" bigint NULL, "roadmap_item_id" uuid NOT NULL, "guideline_chunk_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "roadmap_citations_guideline_chunks_passage" FOREIGN KEY ("guideline_chunk_id") REFERENCES "guideline_chunks" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "roadmap_citations_roadmap_items_roadmap_item" FOREIGN KEY ("roadmap_item_id") REFERENCES "roadmap_items" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "roadmapcitation_roadmap_item_id" to table: "roadmap_citations"
CREATE INDEX "roadmapcitation_roadmap_item_id" ON "roadmap_citations" ("roadmap_item_id");
-- create "slot_waitlist_entries" table
CREATE TABLE "slot_waitlist_entries" ("id" uuid NOT NULL, "kind" character varying NOT NULL, "wanted_from" date NOT NULL, "wanted_until" date NOT NULL, "ended_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "patient_id" uuid NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "slot_waitlist_entries_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "slot_waitlist_entries_patients_patient" FOREIGN KEY ("patient_id") REFERENCES "patients" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "slotwaitlistentry_wanted_until" to table: "slot_waitlist_entries"
CREATE INDEX "slotwaitlistentry_wanted_until" ON "slot_waitlist_entries" ("wanted_until");
-- create "therapist_skills" table
CREATE TABLE "therapist_skills" ("id" bigint NOT NULL GENERATED BY DEFAULT AS IDENTITY, "skill" character varying NOT NULL, "therapist_id" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "therapist_skills_accounts_therapist" FOREIGN KEY ("therapist_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- create index "therapistskill_therapist_id_skill" to table: "therapist_skills"
CREATE UNIQUE INDEX "therapistskill_therapist_id_skill" ON "therapist_skills" ("therapist_id", "skill");
-- create "treatment_consents" table
CREATE TABLE "treatment_consents" ("id" uuid NOT NULL, "decider_kind" character varying NOT NULL, "decider_name" character varying NOT NULL, "decision" character varying NOT NULL, "reason" text NULL, "method" character varying NOT NULL, "evidence_file_id" uuid NULL, "decided_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "roadmap_version_id" uuid NOT NULL, "explained_by" bigint NOT NULL, "representative_id" uuid NULL, "decider_account_id" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "treatment_consents_accounts_decider" FOREIGN KEY ("decider_account_id") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "treatment_consents_accounts_explainer" FOREIGN KEY ("explained_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "treatment_consents_representatives_representative" FOREIGN KEY ("representative_id") REFERENCES "representatives" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "treatment_consents_roadmap_versions_roadmap_version" FOREIGN KEY ("roadmap_version_id") REFERENCES "roadmap_versions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "treatment_consents_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "treatmentconsent_roadmap_version_id" to table: "treatment_consents"
CREATE INDEX "treatmentconsent_roadmap_version_id" ON "treatment_consents" ("roadmap_version_id");

-- +goose Down
-- reverse: create index "treatmentconsent_roadmap_version_id" to table: "treatment_consents"
DROP INDEX "treatmentconsent_roadmap_version_id";
-- reverse: create "treatment_consents" table
DROP TABLE "treatment_consents";
-- reverse: create index "therapistskill_therapist_id_skill" to table: "therapist_skills"
DROP INDEX "therapistskill_therapist_id_skill";
-- reverse: create "therapist_skills" table
DROP TABLE "therapist_skills";
-- reverse: create index "slotwaitlistentry_wanted_until" to table: "slot_waitlist_entries"
DROP INDEX "slotwaitlistentry_wanted_until";
-- reverse: create "slot_waitlist_entries" table
DROP TABLE "slot_waitlist_entries";
-- reverse: create index "roadmapcitation_roadmap_item_id" to table: "roadmap_citations"
DROP INDEX "roadmapcitation_roadmap_item_id";
-- reverse: create "roadmap_citations" table
DROP TABLE "roadmap_citations";
-- reverse: create index "representative_patient_id" to table: "representatives"
DROP INDEX "representative_patient_id";
-- reverse: create "representatives" table
DROP TABLE "representatives";
-- reverse: create index "proposals_one_pending" to table: "proposals"
DROP INDEX "proposals_one_pending";
-- reverse: create index "proposal_episode_id_created_at" to table: "proposals"
DROP INDEX "proposal_episode_id_created_at";
-- reverse: create "proposals" table
DROP TABLE "proposals";
-- reverse: create index "stageassessment_episode_id_recorded_at" to table: "stage_assessments"
DROP INDEX "stageassessment_episode_id_recorded_at";
-- reverse: create index "stageassessment_clinical_record_id" to table: "stage_assessments"
DROP INDEX "stageassessment_clinical_record_id";
-- reverse: create "stage_assessments" table
DROP TABLE "stage_assessments";
-- reverse: create index "notification_account_id_created_at" to table: "notifications"
DROP INDEX "notification_account_id_created_at";
-- reverse: create "notifications" table
DROP TABLE "notifications";
-- reverse: create index "exerciselock_roadmap_item_id" to table: "exercise_locks"
DROP INDEX "exerciselock_roadmap_item_id";
-- reverse: create index "exercise_locks_one_per_reason" to table: "exercise_locks"
DROP INDEX "exercise_locks_one_per_reason";
-- reverse: create "exercise_locks" table
DROP TABLE "exercise_locks";
-- reverse: create index "roadmapitem_roadmap_version_id_technique_id" to table: "roadmap_items"
DROP INDEX "roadmapitem_roadmap_version_id_technique_id";
-- reverse: create "roadmap_items" table
DROP TABLE "roadmap_items";
-- reverse: create index "techniques_code_key" to table: "techniques"
DROP INDEX "techniques_code_key";
-- reverse: create "techniques" table
DROP TABLE "techniques";
-- reverse: create "doctors" table
DROP TABLE "doctors";
-- reverse: create index "doctorchange_created_at" to table: "doctor_changes"
DROP INDEX "doctorchange_created_at";
-- reverse: create index "doctor_changes_one_pending" to table: "doctor_changes"
DROP INDEX "doctor_changes_one_pending";
-- reverse: create "doctor_changes" table
DROP TABLE "doctor_changes";
-- reverse: create "data_breaches" table
DROP TABLE "data_breaches";
-- reverse: create index "clinicalfinding_clinical_record_id" to table: "clinical_findings"
DROP INDEX "clinicalfinding_clinical_record_id";
-- reverse: create "clinical_findings" table
DROP TABLE "clinical_findings";
-- reverse: create index "clinicsetting_key_version_no" to table: "clinic_settings"
DROP INDEX "clinicsetting_key_version_no";
-- reverse: create "clinic_settings" table
DROP TABLE "clinic_settings";
-- reverse: create index "clientrequest_account_id_client_key" to table: "client_requests"
DROP INDEX "clientrequest_account_id_client_key";
-- reverse: create "client_requests" table
DROP TABLE "client_requests";
-- reverse: create index "calltask_created_at" to table: "call_tasks"
DROP INDEX "calltask_created_at";
-- reverse: create index "call_tasks_one_open_per_visit" to table: "call_tasks"
DROP INDEX "call_tasks_one_open_per_visit";
-- reverse: create index "call_tasks_one_open_per_session" to table: "call_tasks"
DROP INDEX "call_tasks_one_open_per_session";
-- reverse: create "call_tasks" table
DROP TABLE "call_tasks";
-- reverse: create index "therapysession_shift_id" to table: "therapy_sessions"
DROP INDEX "therapysession_shift_id";
-- reverse: create index "therapysession_episode_id_starts_at" to table: "therapy_sessions"
DROP INDEX "therapysession_episode_id_starts_at";
-- reverse: create index "therapy_sessions_replaces_session_id_key" to table: "therapy_sessions"
DROP INDEX "therapy_sessions_replaces_session_id_key";
-- reverse: create "therapy_sessions" table
DROP TABLE "therapy_sessions";
-- reverse: create index "assignments_one_therapist_per_skill" to table: "assignments"
DROP INDEX "assignments_one_therapist_per_skill";
-- reverse: create index "assignments_one_main_doctor" to table: "assignments"
DROP INDEX "assignments_one_main_doctor";
-- reverse: create index "assignment_therapist_id" to table: "assignments"
DROP INDEX "assignment_therapist_id";
-- reverse: create index "assignment_episode_id" to table: "assignments"
DROP INDEX "assignment_episode_id";
-- reverse: create index "assignment_doctor_id" to table: "assignments"
DROP INDEX "assignment_doctor_id";
-- reverse: create "assignments" table
DROP TABLE "assignments";
-- reverse: create index "therapyorder_episode_id_created_at" to table: "therapy_orders"
DROP INDEX "therapyorder_episode_id_created_at";
-- reverse: create "therapy_orders" table
DROP TABLE "therapy_orders";
-- reverse: create index "roadmapversion_episode_id_version_no" to table: "roadmap_versions"
DROP INDEX "roadmapversion_episode_id_version_no";
-- reverse: create index "roadmapversion_consent_root_id" to table: "roadmap_versions"
DROP INDEX "roadmapversion_consent_root_id";
-- reverse: create index "roadmap_versions_one_approved" to table: "roadmap_versions"
DROP INDEX "roadmap_versions_one_approved";
-- reverse: create "roadmap_versions" table
DROP TABLE "roadmap_versions";
-- reverse: create index "clinicalrecord_episode_id_version_no" to table: "clinical_records"
DROP INDEX "clinicalrecord_episode_id_version_no";
-- reverse: create "clinical_records" table
DROP TABLE "clinical_records";
-- reverse: create index "visits_replaces_visit_id_key" to table: "visits"
DROP INDEX "visits_replaces_visit_id_key";
-- reverse: create index "visit_starts_at" to table: "visits"
DROP INDEX "visit_starts_at";
-- reverse: create index "visit_shift_id" to table: "visits"
DROP INDEX "visit_shift_id";
-- reverse: create index "visit_patient_id" to table: "visits"
DROP INDEX "visit_patient_id";
-- reverse: create index "visit_episode_id" to table: "visits"
DROP INDEX "visit_episode_id";
-- reverse: create "visits" table
DROP TABLE "visits";
-- reverse: create index "treatmentepisode_patient_id" to table: "treatment_episodes"
DROP INDEX "treatmentepisode_patient_id";
-- reverse: create "treatment_episodes" table
DROP TABLE "treatment_episodes";
-- reverse: create "patients" table
DROP TABLE "patients";
-- reverse: create index "accesslog_patient_id" to table: "access_logs"
DROP INDEX "accesslog_patient_id";
-- reverse: modify "access_logs" table
ALTER TABLE "access_logs" DROP COLUMN "episode_id", DROP COLUMN "patient_id", DROP COLUMN "actor_role";
