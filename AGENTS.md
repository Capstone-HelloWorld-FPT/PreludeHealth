# PreludeHealth

Public repository under a proprietary license (see `LICENSE`): the code is visible but not licensed for reuse. Never publish packages from it (crates.io, npm, …); the only published artifact is the backend's public container image on GHCR, which CI pushes.

## Repository Layout

```
.
├── backend/    REST API — Go (Huma, Ent, PostgreSQL). No server-rendered UI. See backend/AGENTS.md
├── frontend/   Single-page app: Vite + TanStack Router (React 19, TypeScript, React Compiler enabled), consumes the backend API
├── desktop/    Prelude Studio: Windows app (Rust, GPUI) that extracts Bộ Y tế guideline PDFs with PaddleOCR-VL 1.8 for review (see desktop/README.md)
├── archieved/  Old code kept for reference: `backend/` is the previous Laravel for Rust API. Never build on it or edit it
├── turbo.json, go.work, package.json   Turborepo: `backend` (Go workspace) and `frontend` (npm workspace). One `package-lock.json`, at the root
├── compose.local.yml  Local PostgreSQL, Redis, SeaweedFS (S3) and imgproxy
├── Screen/, blobs/, HD_2014.pdf   Reference material: the screen prototype (made-up data), and a guideline with its extraction. Large; open one file at a time
├── AGENTS.md   This file (CLAUDE.md imports it). `backend/` and `frontend/` have their own pair
└── LICENSE
```

Run `npm install` once, then everything from the root with npm:

- `npm run dev`: Docker services, backend and frontend. `npm run up` / `npm run down`: services only
- `npm run check`: format, lint, types and tests. `npm run build`, `npm test`, `npm run lint`: one of them
- `npm run hooks`: enable the git hooks
- Add `-- --filter=backend` or `-- --filter=frontend` to `check`, `build`, `test` or `lint` for one app
- Add a frontend package: `npm install <package> -w frontend`

Turborepo runs these tasks. `desktop/` isn't part of it: run its commands from its own folder.

## Backend (`backend/`)

`backend/AGENTS.md` has its layout, commands and rules; `backend/.spec/` has the spec and the decisions behind it. Read them before working there. In short:

- Code is organized by feature (`internal/features/<slice>/`), over a small shared `internal/platform/`.
- REST only, under `/api`, with problem-details errors. Health check at `/up`, OpenAPI docs at `/docs`.
- Bearer access tokens; the refresh token is an HttpOnly cookie limited to `/api/auth`.
- PostgreSQL only: change `ent/schema/`, run `go generate ./ent`, then `go run ./cmd/migration <name>`.

## Frontend (`frontend/`)

`frontend/AGENTS.md` has its layout, commands and conventions. Read it before working there. In short:

- Vite, TanStack Router and Query, React 19 with React Compiler, shadcn/ui on Base UI, Tailwind CSS v4.
- Code is organized by feature (`src/features/<feature>/`); `src/routes/` stays thin.
- Call the API with `apiFetch` from `@/features/auth`, through TanStack Query. Never store the access token.

## Deployment

Production runs on Dokploy as separate services; each app's `Dockerfile` builds its image.

- Backend: GitHub Actions (`.github/workflows/ci.yml`) deploys it on a push to `main` that touches `backend/`, once CI passes. It builds `backend/Dockerfile` on the `ubuntu-24.04-arm` runner (the Dokploy server is ARM64), pushes `ghcr.io/capstone-helloworld-fpt/prelude-backend:<sha>`, then `.github/scripts/dokploy-deploy.sh` points the Dokploy app at that tag, deploys it and fails the run unless a healthy container runs that image. The container applies pending migrations before it serves. Dokploy's own autodeploy is off for the backend; to roll back, redeploy an older run. The repository secret `DOKPLOY_API_KEY` holds a Dokploy API key. A change that doesn't touch the backend skips its checks, image and deploy.
- Frontend: Dokploy builds and deploys it itself on a push to `main`. Its Docker context is the repository root (the lockfile is there), with Dockerfile `frontend/Dockerfile` and watch paths `frontend/**`, `package.json` and `package-lock.json`.
- Desktop: `.github/workflows/desktop.yml` checks it and builds the Windows installer (Inno Setup) on a push or pull request touching `desktop/`; the installer is a workflow artifact, never a release.

- `prelude.quanphung.dev` → frontend (static files served by Nginx, port 3000; see `frontend/nginx.conf`). Traefik routes `prelude.quanphung.dev/api` straight to the backend.
- `prelude-api.quanphung.dev` → backend (port 8000).
- `prelude-postgres` needs the `vector` extension: use the `pgvector/pgvector:pg19` image.
- Services reach each other on `dokploy-network` by fixed aliases: `prelude-backend`, `prelude-postgres`, `prelude-redis`.
- Images live in the SeaweedFS S3 shared with Vedora (`vedora-blob:8333`, Dokploy project Vedora → Blob), in two buckets: `prelude-public` and `prelude-private`. Never put patient images in `prelude-public`.
- `img.quanphung.dev` → `imgproxy-public` (Dokploy project Shared), one resizer shared by every project and cached by Cloudflare. It reads the `<project>-public` buckets only. URLs are unsigned but presets-only: `/_/<preset>/plain/s3://<bucket>/<key>@<format>`, with presets `w320`, `w640`, `w960`, `w1280`, `w1920`. A Cloudflare WAF rule blocks every other URL shape (chained presets, query strings, any first segment other than `_`), so each image has a fixed set of cached variants. To add a width, add it to `IMGPROXY_PRESETS` on the service and to `imageWidths` in `src/lib/images.ts`.
- `prelude-imgproxy-private` → Prelude's own imgproxy for `prelude-private`, with signed URLs only. It has no domain: only the backend calls it, after checking the user's access. Its URLs never reach a browser, and since imgproxy always sends a one-year public `Cache-Control`, the backend must replace it with `Cache-Control: private, no-store` before returning the image.

## General Rules

- This is a health product: never log, commit, or hard-code patient data, secrets, or credentials. Keep secrets in `.env` (git-ignored); document new keys in `backend/.env.example`.
- Verify changes with `npm run check` before calling work done, and fix what it reports. It needs the services from `npm run up`.
- When a change makes `AGENTS.md`, a README or `backend/.spec/` wrong, update it in the same change. Never suppress lints with `#[allow(...)]` or `eslint-disable` without a brief comment explaining why.

## Git

- Never add AI attribution to commits or pull requests: no `Co-Authored-By: Claude ...` trailer, no "Generated with Claude Code" line, or any similar AI co-author/attribution text.
