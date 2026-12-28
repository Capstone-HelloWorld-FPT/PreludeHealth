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
  migration/main.go     # Writes a migration from the changes in ent/schema
ent/
  schema/               # Ent entity schemas (only active tables)
  migrate/migrations/   # Goose SQL migrations, embedded in the server
internal/
  app.go                # Wires platform + feature slices into net/http + Huma v2
  platform/             # Minimal shared primitives: config, db, audit, auth, rbac, mailer, storage, dbtest
  features/<slice>/     # Colocated vertical slice: endpoint.go, service.go (if needed), *_test.go
```

## Stack
- **HTTP / OpenAPI 3.1**: `github.com/danielgtaylor/huma/v2` (`adapters/humago`) on stdlib `net/http.ServeMux`.
- **ORM & Migrations**: `entgo.io/ent` on PostgreSQL (pgx) + `pressly/goose` (embedded). PostgreSQL only.
- **Auth & AuthZ**: Email + Password (Argon2id) + Email OTP + HS256 JWT + opaque refresh sessions. Pure Permission-Based Auth (`permission_nodes`, scoped/expiring `role_parents` with cycle check, scoped/expiring `account_roles`, `SUPER_ADMINS`). No hardcoded role names.
- **Storage & Mail**: Pure Go AWS SigV4 presigned S3 requests (browsers upload avatars; the server keeps guideline PDFs), private Imgproxy HMAC-SHA256 (`Cache-Control: private, no-store`), Resend HTTP API mailer.
- **AI**: `github.com/grafana/ai-sdk` + `providers/openai-compatible` for the chat (`internal/features/chat`), which `@ai-sdk/react` reads as is. `github.com/cloudwego/eino-ext/components/embedding/openai` embeds the guidelines.

## Commands
- Verify everything: `go vet ./... && go test ./... && go build ./...` (or `npm run check -- --filter=backend` from the root). Tests need PostgreSQL (`npm run up`); each one creates and drops its own database on `TEST_DATABASE_URL`'s server.
- Run the server with pending migrations applied: `go run ./cmd/server -migrate`
- Regenerate Ent after editing `ent/schema/*.go`: `go generate ./ent`
- Create a migration from schema changes: `go run ./cmd/migration <name>` (replays the existing ones in a scratch database beside `DATABASE_URL`)
- After writing or editing a migration by hand: `go run ./cmd/migration -rehash`. Wrap functions and triggers in `-- +goose StatementBegin` / `StatementEnd`. Never edit a migration that has been deployed.
- Apply migrations only: `go run ./cmd/server -migrate-only`
- Export OpenAPI 3.1 for TypeScript SDK: `go run ./cmd/openapi > openapi.json`

## Rules for Adding a Feature Slice
1. Create `internal/features/<feature>/` with `endpoint.go`, optional `service.go`, and colocated `*_test.go`.
2. Authorize using `checker.RequireAny(ctx, p.Account, rbac.<Permission>)` — never check role names directly.
3. Query Ent directly inside the slice; wrap writes + `audit.By(...).Record(ctx, tx.Client())` in `db.WithTx`.
4. Anything that changes permissions or roles must call `checker.RequireMayChangeNode` / `RequireMayChangeRole` first.
5. Protect plain `net/http` handlers with `authenticator.Handler`, never by parsing the token yourself.
6. Set-or-update writes use a unique index with `OnConflictColumns(...)`, never query-then-write.
7. Register the slice in `internal/app.go`.
8. Keep files cohesive (< 250 lines when practical), prefer Go stdlib, and never leave dead code or legacy shims behind.
