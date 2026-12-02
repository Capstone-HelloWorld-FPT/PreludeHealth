COMPOSE := docker compose -f compose.local.yml

.PHONY: dev up down backend frontend

# Postgres + Redis in Docker, then the API (server + queue) and Vite side by side; Ctrl+C stops both.
dev: up
	$(MAKE) -j2 backend frontend

up:
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) down

backend:
	cd backend && laravel dev

frontend:
	cd frontend && npm run dev
