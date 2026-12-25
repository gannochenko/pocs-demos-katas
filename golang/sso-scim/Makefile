COMPOSE := docker compose --env-file env.local

bootstrap:
	@go install github.com/joho/godotenv/cmd/godotenv@v1.5.1
	@cd apps/auth && npm ci

env:
	@./scripts/env.sh

run_infra:
	@$(COMPOSE) up

migrate_auth:
	@cd apps/auth && npm run migrate

run_auth:
	@cd apps/auth && npm run dev

run_api:
	@cd apps/api && godotenv -f ../../env.local go run ./cmd/api

smoke:
	@./scripts/smoke.sh

test:
	@cd apps/auth && npm run typecheck
	@cd apps/api && go test -race ./...

.PHONY: bootstrap env run_infra migrate_auth run_auth run_api smoke test
