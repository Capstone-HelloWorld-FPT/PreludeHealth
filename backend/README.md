# PreludeHealth Backend (Go)

Clean, Go-native REST API built with:
- **HTTP / OpenAPI 3.1**: [Huma v2](https://huma.rocks) on Go standard library `net/http` (`humago` adapter)
- **ORM & Migrations**: [Ent](https://entgo.io) on PostgreSQL + [Goose](https://pressly.github.io/goose/) SQL migrations, embedded in the server
- **AI**: [CloudWeGo Eino](https://github.com/cloudwego/eino) (`eino-ext/components/model/openai`) + Vercel AI SDK UI Message Stream Protocol (`x-vercel-ai-ui-message-stream: v1`) SSE wrapper
- **Auth / AuthZ**: Argon2id passwords, email OTP, HS256 JWT + rotating refresh sessions, permission nodes with scoped and expiring roles, append-only `access_logs`

## Common Commands

```bash
# Once: create .env, then set JWT_SECRET in it (openssl rand -hex 32)
cp .env.example .env

# Apply pending migrations and run the API (docs at http://localhost:8000/docs)
go run ./cmd/server -migrate

# After editing ent/schema/*.go: regenerate Ent, then write the migration
go generate ./ent
go run ./cmd/migration <name>

# Export OpenAPI 3.1 JSON
go run ./cmd/openapi > openapi.json

# Tests; they need the PostgreSQL that `npm run up` starts
go test ./...
```
