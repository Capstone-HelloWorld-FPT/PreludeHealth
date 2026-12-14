# PreludeHealth

Public repository under a proprietary license (see `LICENSE`): the code is visible but not licensed for reuse. Never publish packages from it (crates.io, npm, …); the only published artifact is the backend's public container image on GHCR, which CI pushes.

## Repository Layout

```
.
├── backend/    REST API — Laravel for Rust (PostgreSQL, Redis). No server-rendered UI.
├── frontend/   TanStack Start (React 19, TypeScript, SSR, React Compiler enabled), consumes the backend API
├── desktop/    Prelude Studio: Windows app (Rust, GPUI) that extracts Bộ Y tế guideline PDFs with PaddleOCR-VL 1.8 for review (see desktop/README.md)
├── .agents/    Agent skills for the backend (see "Skills" below)
├── Makefile    `make dev`: Docker services + backend + frontend. `make up` / `make down`: services only. `make check`: all checks. `make hooks`: enable git hooks
├── compose.local.yml  Local PostgreSQL + Redis
├── AGENTS.md   This file (CLAUDE.md imports it)
└── LICENSE
```

Each app is an independent project. Run commands from inside the app's folder, never from the root.

## Backend (`backend/`)

### Layout

- `src/app.rs` — Application configuration (`Application::configure()`): migrations, routing, middleware, auth.
- `src/routes/api.rs` — All HTTP routes. Registered in the `api` group: stateless, prefixed with `/api`, JSON errors. Health check at `/up`.
- `src/http/handlers/` — Request handlers organized by resource (create it when adding the first endpoint).
- `src/models/` — Database models, factories and policies.
- `src/services/` — Domain logic the handlers, jobs and commands share. `src/jobs/` — Queued jobs. `src/console/` — Commands.
- `src/config/` — Configuration sections (`ai`, `cors`, `database`, …).
- `database/migrations/` — Migrations (forward-only). `database/seeders/` — Seeders.
- `crates/` — Local crates of the workspace, for code that isn't about this app. Cargo commands cover them too.
- `tests/` — HTTP feature tests (`#[laravel::test]`). Require a running PostgreSQL.

### Guidelines (Ministry of Health documents, searched by RAG)

- A guideline (one decree) has revisions: `draft` (blocks reviewed in Prelude Studio) → `approved` (text locked) → `published` (the only one searched) → `archived`. The web's management area does every step after the block review.
- Sections and chunks are derived from the approved Markdown headings by `services/guideline_outline.rs`: level 1 is a disease or a technique, deeper levels are its sections. Never edit chunks; correct the blocks and publish again.
- Publishing embeds the chunks in a queued job, so it needs a running queue worker. It also needs PostgreSQL with pgvector, and `AI_GATEWAY_API_KEY`: both models in `config/ai.rs` are called through the Vercel AI Gateway. After changing the embedding model, run `guidelines:embed`.
- The chat at `/app` is `POST /api/chat-messages`: `services/guideline_chat.rs` is a Rig agent that searches the guidelines with a tool, and the `rig-ui-message-stream` crate turns its run into the AI SDK's [UI message stream](https://ai-sdk.dev/docs/ai-sdk-ui/stream-protocol) for `useChat`. Before it, `services/chat_screening.rs` has a small model block questions that aren't medical and prompt injections; a conversation without a verdict is never answered.
- Questions may describe a patient: never log or store them. The finished reply's metadata says whether it cites passages it found; the page warns when it doesn't.

### Commands

- Everything (from the repo root): `make dev` — starts PostgreSQL + Redis, then `laravel dev` here and `npm run dev` in `frontend/`
- Dev (server + queue worker + scheduler, hot-reloading): `laravel dev` (runs `npm run dev` from `package.json`); needs `watchexec` (`cargo install --locked watchexec-cli`) and `npm install` once
- Run server alone: `cargo run` (queue worker: `cargo run -- queue:work`)
- Tests: `cargo test` (filter by name, e.g. `cargo test posts`)
- App commands: `laravel <command>` (e.g. `laravel migrate`, `laravel route:list`), or `cargo run -- <command>`
- Lint / format: `cargo clippy --all-targets -- -D warnings` / `cargo fmt` (or `make check-backend` from the repo root; strict lints are configured in `Cargo.toml` and `clippy.toml`)

### Conventions

- Check the installed framework docs first. Never guess Laravel for Rust APIs from Laravel PHP or other Rust frameworks — use the `writing-laravel-rust-apps` skill to read the docs for the installed `laravel-rust` version.
- REST only: return `Json<T>` / `laravel::Result<Json<T>>`, never HTML, views or Inertia pages. Ignore Inertia/session/form sections in the skills and docs. Use proper status codes (`201` create, `204` delete, `401`/`403`, `404`, `422` validation).
- Keep handlers lean and resource-oriented (`index`, `show`, `store`, `update`, `destroy` — no `create`/`edit`). For operations that don't fit, add a focused sub-resource handler instead of custom verbs.
- Authentication is stateless (no sessions or cookies): use a bearer-token `RequestGuard` with `Authenticate::via` (see `authentication.md#request-guards`). No guard is registered yet.
- Match existing patterns in sibling files. Organize by domain; keep a model's factory and policy in the model's file.
- Write direct, idiomatic Rust: clear domain names, short cohesive functions, shallow structure, no speculative abstractions. Comment only the non-obvious *why*.
- Test behavior with HTTP feature tests against `/api/...` (`app.get`, `app.post`, …) and subsystem fakes (`queue::fake`, `mail::fake`, …). Don't test the framework itself.

## Frontend (`frontend/`)

### Layout

Stack: TanStack Start (file-based TanStack Router, SSR on a Nitro Node server), TanStack Query v5, shadcn/ui (Base UI, `base-rhea` style), Tailwind CSS v4.

- `src/router.tsx` — `getRouter()`: creates the router and a per-request `QueryClient` (router context), wired with `setupRouterSsrQueryIntegration`.
- `src/routes/` — File-based routes. `__root.tsx` holds the HTML shell, head tags, devtools and the 404 page. `src/routeTree.gen.ts` is generated: never edit it.
- `src/features/<feature>/` — Feature-based code. Each feature owns `components/`, `api/` (fetchers and TanStack Query options for its `/api` endpoints), `hooks/`, `types/`, and an `index.ts` that is its only public entry: import from `@/features/<feature>`, never from its internals. Inside a feature, use relative imports. Examples: `features/landing` (landing page and its `seo.ts` head tags), `features/chat` (the chat at `/app`).
- `src/routes/` stays thin: a route file wires `head` and `component` from a feature.
- `src/components/layout/` — Shared site chrome (header, footer, wordmark). `src/components/ui/` — shadcn/ui components (generated by the CLI; don't hand-write them).
- `src/lib/site.ts` — Site name and production origin for canonical URLs. `src/lib/utils.ts` — `cn`. `src/styles.css` — Tailwind + shadcn theme tokens.
- Images: show them with `Image` from `@/components/image` (`@unpic/react` over imgproxy; `src` is the object key in `prelude-public`, e.g. `site/og.png`). For a plain URL (meta tags, JSON-LD), use `imageUrl` from `@/lib/images`. Upload new images to `prelude-public` (under `site/` for site assets); don't add them to `public/`.
- `public/` — Only files browsers or crawlers fetch from the site root: favicons, `apple-touch-icon.png`, the manifest and its icons, `robots.txt`, `sitemap.xml`.
- Import alias: `@/*` → `src/*`.

### Commands

- Dev server: `npm run dev` (port 3000; Nitro's `devProxy` forwards `/api` to the backend at `http://localhost:8000`)
- Build: `npm run build` (output in `.output/`; run it with `node .output/server/index.mjs`)
- Typecheck / lint / format: `npm run typecheck` / `npm run lint` / `npm run format`
- Add a shadcn component: `npx shadcn@latest add <component>`

### Conventions

- Function components and hooks only, strict TypeScript.
- React Compiler handles memoization — don't add `useMemo` / `useCallback` / `memo` by default.
- Server state goes through TanStack Query (`useQuery` / `useMutation`), never `useEffect` + `fetch`. Keep query keys consistent arrays (e.g. `['patients', id]`); invalidate on mutation success. Get the client from route context (`context.queryClient`) or `useQueryClient()`, never a module-level singleton (it would be shared between users during SSR).
- Routing: add a file under `src/routes/` (`createFileRoute`). Use `<Link>` / `useNavigate` from `@tanstack/react-router`, not `<a href>`, for internal navigation.
- UI: build with shadcn/ui components and Tailwind utilities; theme via CSS variables in `styles.css`. Base UI uses the `render` prop (not `asChild`) for polymorphism, e.g. `<Button nativeButton={false} render={<Link to="/" />}>`.
- Talk to the backend only through its relative `/api` endpoints, from the browser. Code that runs on the server during SSR (loaders, server functions) has no `/api` proxy and no user token: keep API calls in components via TanStack Query, or mark the route `ssr: false`.

## Deployment

Production runs on Dokploy as separate services; each app's `Dockerfile` builds its image.

- Backend: GitHub Actions (`.github/workflows/ci.yml`) deploys it on a push to `main` that touches `backend/`, once CI passes. It builds the release binary on the `ubuntu-24.04-arm` runner (the Dokploy server is ARM64) (mold linker, `Swatinem/rust-cache`), packages it with `backend/Dockerfile` (which copies `target/release/backend`, never compiles), pushes `ghcr.io/capstone-helloworld-fpt/prelude-backend:<sha>`, then `.github/scripts/dokploy-deploy.sh` points the Dokploy app at that tag, deploys it and fails the run unless a healthy container runs that image. Dokploy's own autodeploy is off for the backend; to roll back, redeploy an older run. The repository secret `DOKPLOY_API_KEY` holds a Dokploy API key.
- Frontend: Dokploy builds and deploys it itself on a push to `main` (watch path `frontend/**`).
- Desktop: `.github/workflows/desktop.yml` checks it and builds the Windows installer (Inno Setup) on a push or pull request touching `desktop/`; the installer is a workflow artifact, never a release.

- `prelude.quanphung.dev` → frontend (Node, port 3000). Traefik routes `prelude.quanphung.dev/api` straight to the backend.
- `prelude-api.quanphung.dev` → backend (port 8000). Its `TRUSTED_HOSTS` lists both domains, since the backend answers only trusted hosts in production.
- `prelude-postgres` needs the `vector` extension: use the `pgvector/pgvector:pg19` image. The backend also needs a `queue:work` process.
- Services reach each other on `dokploy-network` by fixed aliases: `prelude-backend`, `prelude-postgres`, `prelude-redis`.
- Images live in the SeaweedFS S3 shared with Vedora (`vedora-blob:8333`, Dokploy project Vedora → Blob), in two buckets: `prelude-public` and `prelude-private`. Never put patient images in `prelude-public`.
- `img.quanphung.dev` → `imgproxy-public` (Dokploy project Shared), one resizer shared by every project and cached by Cloudflare. It reads the `<project>-public` buckets only. URLs are unsigned but presets-only: `/_/<preset>/plain/s3://<bucket>/<key>@<format>`, with presets `w320`, `w640`, `w960`, `w1280`, `w1920`. A Cloudflare WAF rule blocks every other URL shape (chained presets, query strings, any first segment other than `_`), so each image has a fixed set of cached variants. To add a width, add it to `IMGPROXY_PRESETS` on the service and to `imageWidths` in `src/lib/images.ts`.
- `prelude-imgproxy-private` → Prelude's own imgproxy for `prelude-private`, with signed URLs only. It has no domain: only the backend calls it, after checking the user's access. Its URLs never reach a browser, and since imgproxy always sends a one-year public `Cache-Control`, the backend must replace it with `Cache-Control: private, no-store` before returning the image.

## General Rules

- This is a health product: never log, commit, or hard-code patient data, secrets, or credentials. Keep secrets in `.env` (git-ignored); document new keys in `backend/.env.example`.
- Verify changes with `make check-backend`, `make check-frontend`, or `make check` before calling work done. Never suppress lints with `#[allow(...)]` or `eslint-disable` without a brief comment explaining why.

## Git

- Never add AI attribution to commits or pull requests: no `Co-Authored-By: Claude ...` trailer, no "Generated with Claude Code" line, or any similar AI co-author/attribution text.

## Skills

Load the relevant skill under `.agents/skills/` when working on the backend:

- `writing-laravel-rust-apps` — Framework docs, app structure, resource handlers, Rust style.
- `database-and-models` — Models, typed queries, relationships, migrations, schema builder, factories.
- `validation-and-input` — Typed request bodies (`Valid<T>`), query structs (`Query<T>`), custom rules.
- `auth-and-authorization` — Request guards, `#[policy]` structs, permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, scheduled tasks.
- `testing-laravel-rust-apps` — Feature tests, database/factory/seeder setup, fakes, testing jobs directly.
