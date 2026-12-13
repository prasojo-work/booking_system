SHELL := /bin/bash
.DEFAULT_GOAL := help

API_DIR := backend
WEB_DIR := frontend
API_URL := http://localhost:8080
TEST_DATABASE_URL ?= postgres://app:secret@localhost:5432/train_booking_test?sslmode=disable

.PHONY: help up down logs seed api web dev test test-integration loadtest build fmt clean reset-db docker-up docker-down docker-logs docker-reset

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

up: ## Start Postgres + Redis (Docker)
	docker compose up -d postgres redis

down: ## Stop local infrastructure
	docker compose down

logs: ## Tail infrastructure logs
	docker compose logs -f --tail=100

seed: ## Run migrations + seed demo data
	cd $(API_DIR) && go run ./cmd/seed

api: ## Run the Go API on :8080 (needs `make up`)
	cd $(API_DIR) && go run ./cmd/api

web: ## Run Next.js on :3000
	cd $(WEB_DIR) && npm run dev

dev: ## Print the two-terminal dev workflow
	@echo "Terminal 1: make up && make api"
	@echo "Terminal 2: make web"
	@echo "Then open http://localhost:3000"

test: ## Run unit tests
	cd $(API_DIR) && go test ./... -count=1

test-integration: ## Run concurrency + idempotency integration tests (needs `make up`)
	cd $(API_DIR) && TEST_DATABASE_URL="$(TEST_DATABASE_URL)" \
		TEST_REDIS_URL="redis://localhost:6379" \
		go test ./internal/booking/... ./internal/payment/... -race -count=1 -p 1 -v

loadtest: ## Prove 1-of-100 wins (start API with RATE_LIMIT_*=100000 first)
	cd $(API_DIR) && go run ./cmd/loadtest -base-url $(API_URL) -concurrency 100

build: ## Production builds for API and web
	cd $(API_DIR) && CGO_ENABLED=0 go build -trimpath -o bin/api ./cmd/api
	cd $(WEB_DIR) && npm run build

fmt: ## Format Go and type-check TypeScript
	cd $(API_DIR) && gofmt -w ./cmd ./internal
	cd $(WEB_DIR) && npx tsc --noEmit

clean: ## Remove build output and build caches
	rm -rf $(API_DIR)/bin $(WEB_DIR)/.next $(WEB_DIR)/out

docker-up: ## Build + run the full Docker stack (api + web + postgres + redis)
	docker compose -f docker-compose.full.yml up --build -d

docker-down: ## Stop the full Docker stack
	docker compose -f docker-compose.full.yml down

docker-logs: ## Tail logs from the full Docker stack
	docker compose -f docker-compose.full.yml logs -f --tail=100

docker-reset: ## Stop the full stack and delete its database volume (destructive!)
	docker compose -f docker-compose.full.yml down -v

reset-db: ## Destroy local Postgres volume (destructive!)
	docker compose down -v
	@echo "Postgres volume removed. Run 'make up' then 'make seed'."
