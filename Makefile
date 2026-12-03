COMPOSE := docker compose -f compose.local.yml

.PHONY: dev up down backend frontend lint-backend check-backend check-frontend check hooks

# Postgres, Redis and SeaweedFS (S3) in Docker, then the API (server + queue) and Vite side by side; Ctrl+C stops both.
dev: up
	$(MAKE) -j2 backend frontend

up:
	$(COMPOSE) up -d --wait
	$(COMPOSE) run --rm seaweedfs-buckets

down:
	$(COMPOSE) down

backend:
	cd backend && laravel dev

frontend:
	cd frontend && npm run dev

lint-backend:
	cd backend && cargo fmt --check
	cd backend && cargo clippy --all-targets -- -D warnings

check-backend: lint-backend
	cd backend && cargo test

check-frontend:
	cd frontend && npm run typecheck
	cd frontend && npm run lint
	cd frontend && npm run check

check: check-backend check-frontend

hooks:
	git config core.hooksPath .githooks
