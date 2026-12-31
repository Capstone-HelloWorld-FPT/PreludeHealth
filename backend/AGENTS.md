# PreludeHealth Backend (Go) — Agent Rules

## Architecture: Vertical Slice (Agent-First) + Pure Permission-Based Auth
Code is organized by **business feature**, never by horizontal technical layers. See `.spec/spec.md` and `.spec/adr.md` for full requirements.

```text
.spec/
  spec.md               # Authoritative backend spec (Email+OTP + Permission-Based Auth)
  adr.md                # Architecture decision records
cmd/
  server/main.go        # HTTP entrypoint only
  openapi/main.go       # Emits OpenAPI 3.1 JSON (no DB needed)
  seed/                 # Fills a local database with a made-up clinic
  migration/main.go     # Writes a migration from the changes in ent/schema
ent/
  schema/               # Ent entity schemas (only active tables). The rest of ent/ is generated: never edit it
  migrate/migrations/   # Goose SQL migrations, embedded in the server
internal/
  api/                  # Wires platform + feature slices into net/http + Huma v2 (api.go), and holds the API tests:
                        # they send HTTP requests to the whole app, on a real database (harness_test.go has the helpers)
  demo/                 # Made-up versions of parts that aren't built, only with APP_ENV=local and DEMO_PARTS
  platform/             # Minimal shared primitives: config, db, audit, authn, ratelimit, rbac, rest (409 codes, cursors),
                        # settings (the clinic's numbers), care (who an account is to a patient), mailer, storage, dbtest
  features/<slice>/     # Vertical slice. <slice>.go holds Feature and every route; other files are named after what they do
```

## Where Things Are
Start at `<slice>/<slice>.go`: it lists every route and the method that serves it.

| Slice | Files |
|---|---|
| `auth` | `register.go` (relatives, with an invitation code), `login.go`, `session.go` (refresh, sign-out, how long a session lasts), `idle_lock.go` (unlocking; `platform/authn/idle.go` locks), `verify_email.go`, `password_links.go` (accounts the clinic makes, and the emailed links that set a password; `accounts` and `patients` use it), `activate.go` (using such a link), `passwords.go` (forgotten, changed), `email_change.go` (a new sign-in email), `terms.go` (accepting them at sign-up), `studio.go` (Prelude Studio's sign-in), `account.go` (`AccountDTO`, `/auth/me`) |
| `terms` | `terms.go`: the versions of the terms of use, publishing the next one, and who still has to accept (`platform/authn` refuses them everything else) |
| `accounts` | Managing other people's accounts: `accounts.go` (list), `staff.go` (create, invite, rename, change their email, lock their work), `violations.go` (warn whoever broke the terms of use, lock and unlock their account), `permissions.go`, `roles.go` |
| `roles` | `library.go` (list, show), `manage.go` (create, update, delete), `permissions.go`, `parents.go` |
| `permissions` | The permission catalog and the caller's own roles |
| `auditlogs` | The audit log's page. `platform/audit` writes it |
| `profile` | `profile.go` (details), `avatar.go` |
| `guidelines` | `library.go` (list, show), `manage.go` (add, correct, delete), `files.go` (PDFs), `drafts.go`, `blocks.go`, `claims.go` (who works on which pages), `review.go`, `publisher.go`, `embedder.go`, `searcher.go`. `outline/` splits a guideline into passages |
| `documents` | PDFs read into Markdown on the web: `documents.go` (list, show, pages, start), `files.go` (upload, download), `pdf.go` (PDFium: metadata, page images), `reader.go` (the model's batches and its prompt), `processor.go` (background work: sends and collects them, on the `gocron` scheduler that `cmd/server` creates) |
| `chat` | `chat.go` (the assistant), `access.go` (who may ask it), `prompt.go`, `citations.go` |
| `treatment` | `examinations.go` (what a doctor enters and its checks, list), `examination_store.go`, `examination_view.go`, `findings.go` (the questions of an examination), `fitness.go` (whether outpatient treatment is safe), `discharge_papers.go`, `emergencies.go`, `time_stage.go` (counted from the onset, or a doctor's override), `goals.go`, `exercise.go` (a technique on one limb), `drafts.go` (writing a draft; `draft_requirements.go` says what is missing first, `draft_options.go` which exercises fit and their sources, `draft_items.go` keeps the chosen ones, `draft_order.go` suggests their order, `draft_carry.go` keeps what an outdated draft had), `suggestions.go` (an AI drafts from the suitable exercises; `suggestion_passages.go` finds their guideline passages, `suggestion_request.go` is all that is sent, `suggestion_check.go` what is kept of the answer, `suggestion_marks.go` which exercises the AI suggested), `roadmaps.go` (show, list), `decisions.go` (approve, reject), `source_changes.go` (a cited guideline is no longer in force), `pauses.go`, `recheck.go` (locks after a new examination or score), `scores.go` (Barthel and FIM), `consents.go`, `clinic_consents.go` (the head decides for whoever has nobody), `stages.go`, `proposals.go`, `proposal_changes.go`, `proposal_decisions.go`, `waiting.go` (what waits for the main doctor), `training.go` (a session's work, exercises at home, results), `session_corrections.go` (new versions of a session's record), `caregiver_exercises.go`, `own_record.go`, `home_marks.go`, `home_state.go`, `skipped.go` (missed days at home), `alerts.go` (feeling unwell), `chat_alerts.go` (an emergency sign told to the assistant), `chat_context.go` and `chat_context_groups.go` (the de-identified data the assistant may use), `reminders.go` |
| `exercises` | `exercises.go` (the catalogue and its approval), `catalogue.go` (the guideline's table, one rule per exercise; `catalogue_conditions.go` names what it asks about), `rules.go` (from a rule to a group), `conditions.go`, `answers.go`, `regions.go`, `timing.go` (yes, no or unknown from an examination), `state.go` (what an examination says), `fits.go` (`care.ExerciseFits`) |
| `uploads` | Files attached as evidence, in the private bucket: `uploads.go` (store, signed consents), `discharge_papers.go`, `representative_papers.go` |
| `staffing` | `orders.go` (therapy orders), `therapists.go` (candidates, assign, change, handover), `assessments.go` (scoring the patient for an order), `doctor_changes.go`, `closure.go` (ending the treatment), `hospital_stays.go`, `long_stays.go`, `absence_reviews.go` (a patient who stopped coming), `closure_checklist.go`, `closure_form.go`, `leaving.go` and `open_work.go` (staff leaving), `deaths.go`, `clinic_role.go` (who is a doctor or a therapist), `practice_registration.go` (the versions of their practising registration), `practice_reports.go` (what the health authority has to be told, reminders), `practice_export.go` (the CSV list) |
| `bookings` | `visits.go` (list, show, book), `visit_changes.go`, `covering.go`, `covering_session.go`, `missed.go`, `sessions.go`, `book_session.go` (book, check in), `appointments.go` (the patient's own), `waitlist.go`, `calls.go` (whom the reception phones), `planned.go` (planned weeks) |
| `patients` | `patients.go` (find, show), `registration.go`, `accounts.go` (their accounts and links, invitation codes for relatives), `episodes.go` (start treatment, doctors with room), `wishes.go` (who uses the app and what they agreed to), `signing_codes.go` (emailed codes that sign a consent), `decision_maker.go` (who decides), `capacity.go` (assessing that), `representatives.go` and `representative_papers.go` (who represents them), `control.go` (what a change of it takes), `reminders.go` (turning 18) |
| `shifts` | `shifts.go` (list, draft), `plan.go` (when somebody may have a shift), `confirm.go` (change, confirm: only a confirmed shift is ever booked), `own.go` (the caller's own shifts, and a collaborator's free time), `affected_bookings.go` (list, possible covers), `close.go` (close and ask the reception to rebook), `calendar.go` (slots: how the other slices book them), `closures.go` (opening hours, days off, the yearly reminder), `close_days.go` (what a day off closes), `days_off.go` (`care.DaysOff`, and whether a shift is within the opening hours) |
| `notifications` | `notifications.go` (the caller's own notices; `care.Tell` writes them), `emails.go` (emails the unread ones) |
| `clinicsettings` | Reading and changing the numbers in `platform/settings`, `clinic.go` (who the clinic is and how to reach it) |
| `delegations` | Another doctor stands in for an absent department head: `delegations.go` (list, create, revoke), `options.go` (what the form offers), `absence.go` (the 90-day rule, reminders). `platform/rbac/lent.go` gives the permissions |
| `databreaches` | `databreaches.go`, `reminders.go` (the legal deadlines) |
| `caregivers` | `caregivers.go` (list), `invite.go` (code and redeem), `permissions.go` (approve, change, end), `links.go` (`care.Caregivers`), `access_history.go` |
| `exercisevideos` | `videos.go` (upload and view), `probe.go` (type and length of the file), `cleanup.go` (delete after the treatment ends) |
| `incidents` | `incidents.go` (list, show: the reporter and the head only), `report.go`, `review.go` (rank and prevention), `reminders.go` (the 60 days) |
| `downtime` | `downtime.go` (make, list, record openings), `content.go` (what each file holds), `seal.go` (encrypted web page), `restore.go` (what to check after a restore) |
| `outages` | `outages.go` (start, end, close once every paper sheet is in), `backfill.go` (type in paper, keep the lock, choose between versions) |
| `complaints` | `visibility.go` (who sees what), `responders.go` (who answers), `receive.go`, `list.go`, `handle.go` (acknowledge, reroute), `answer.go` (extend, answer), `reminders.go` |
| `datarequests` | `requester.go` (who may ask), `visibility.go` (who sees what), `handlers.go` (who handles), `deadlines.go`, `receive.go`, `list.go`, `options.go`, `present.go`, `actions.go` (what the caller may do), `handle.go` (acknowledge, reassign), `answer.go` (extend, answer), `erasure.go` (what an erasure keeps and removes), `reminders.go` |

`platform/care` is what the treatment slices share: `access.go` (relations, and `WorksHere`: who still works at the clinic), `asker.go` (who asks the assistant, and about whom), `ports.go` (parts that aren't built yet; until connected in `api.NewClinic` they answer `503`), `cases.go`, `notify.go`, `calls.go`, `clinic_consent.go` (the latest answer to a roadmap, and asking the clinic to decide), `practice.go` (who may be given work, and the reports owed), `once.go` (`client_key`), `deadlines.go` (working days), `pending_log.go` (writes what an emergency logged while the log was down), `limbs.go` (the body regions an exercise is done on), `suggester.go` (what an AI that suggests exercises gets and answers). `internal/api/reminders.go` schedules their background work.

`features/auth` is the endpoints; `platform/authn` is tokens, passwords and the middleware that reads the caller (`authn.FromContext`).

## Stack
- **HTTP / OpenAPI 3.1**: `github.com/danielgtaylor/huma/v2` (`adapters/humago`) on stdlib `net/http.ServeMux`.
- **ORM & Migrations**: `entgo.io/ent` on PostgreSQL (pgx) + `pressly/goose` (embedded). PostgreSQL only.
- **Auth & AuthZ**: Email + Password (Argon2id) + Email OTP + HS256 JWT + opaque refresh sessions. Pure Permission-Based Auth (`permission_nodes`, scoped/expiring `role_parents` with cycle check, scoped/expiring `account_roles`, `SUPER_ADMINS`). No hardcoded role names.
- **Storage & Mail**: AWS SDK v2 S3 (`storage.S3`: presigned avatar uploads + guideline PDFs), private Imgproxy HMAC-SHA256 (`Cache-Control: private, no-store`), Resend HTTP API mailer.
- **AI**: Everything goes through Anthropic's Messages API on `AI_BASE_URL` (Vercel AI Gateway). The chat uses `github.com/grafana/ai-sdk` + `providers/anthropic`, whose stream `@ai-sdk/react` reads as is. `documents/reader.go` uses `anthropic-sdk-go` for Message Batches, on the major version that the provider uses; `klippa-app/go-pdfium` renders the pages as WebAssembly (no CGO). Anthropic has no embeddings, so `guidelines/embedder.go` calls the gateway's `/v1/embeddings` with `net/http`.

## Commands
- Verify everything: `go vet ./... && go test ./... && go build ./...` (or `npm run check -- --filter=backend` from the root). Tests need PostgreSQL (`npm run up`); each one creates and drops its own database on `TEST_DATABASE_URL`'s server.
- Run one API test: `go test ./internal/api -run TestFiveWrongPasswordsLockTheAccount`
- Run the server with pending migrations applied: `go run ./cmd/server -migrate`
- Regenerate Ent after editing `ent/schema/*.go`: `go generate ./ent`
- Create a migration from schema changes: `go run ./cmd/migration <name>` (replays the existing ones in a scratch database beside `DATABASE_URL`)
- After writing or editing a migration by hand: `go run ./cmd/migration -rehash`. Wrap functions and triggers in `-- +goose StatementBegin` / `StatementEnd`. Never edit a migration that has been deployed.
- Fill the local database with a made-up clinic, and add the days that came since: `go run ./cmd/seed` (set `DEMO_PASSWORD` in `.env`; it refuses any database that isn't on this computer)
- Apply migrations only: `go run ./cmd/server -migrate-only`
- Export OpenAPI 3.1 for TypeScript SDK: `go run ./cmd/openapi > openapi.json`

## Rules for Adding a Feature Slice
1. Create `internal/features/<feature>/` with `<feature>.go` for `Feature` and its routes: `Register` only lists routes and points each to a named method. Put each task in a file named after it, with its inputs, outputs and handlers together; no `dto.go`, `endpoint.go` or `utils.go`. Test pure logic beside it, and endpoints in `internal/api/*_test.go` with `newApp`, once per test.
2. Authorize using `checker.RequireAny(ctx, p.Account, rbac.<Permission>)` — never check role names directly. For anything about one patient use `clinic.Require(...)` instead: it wants the permission **and** the relation to that patient, and logs a refusal. Call it before opening the transaction.
3. Query Ent directly inside the slice; wrap writes + `audit.By(...).Record(ctx, tx.Client())` in `db.WithTx`.
4. Anything that changes permissions or roles must call `checker.RequireMayChangeNode` / `RequireMayChangeRole` first.
5. Protect plain `net/http` handlers with `authenticator.Handler`, never by parsing the token yourself.
6. Set-or-update writes use a unique index with `OnConflictColumns(...)`, never query-then-write.
7. Register the slice in `internal/api/api.go`.
8. Keep files cohesive (< 250 lines when practical), prefer Go stdlib, and never leave dead code or legacy shims behind.
9. Write every message people can read in Vietnamese ("người bệnh", never "bệnh nhân"), including error details and permission labels. Error codes, logs and API docs stay in English.
