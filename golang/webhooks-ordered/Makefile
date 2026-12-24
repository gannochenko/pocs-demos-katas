OPENAPI_DIR := ./contracts/openapi

bootstrap:
	@go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.5.0
	@go install github.com/joho/godotenv/cmd/godotenv@v1.5.1

run_infra:
	@docker compose up

migrate_gateway:
	@cd apps/gateway && godotenv -f ../../env.local go run ./cmd/migrate

run_gateway:
	@cd apps/gateway && godotenv -f ../../env.local go run ./cmd/gateway

# No critical section, and a pause between reading and writing an order: watch the payments get lost
run_gateway_unsafe:
	@cd apps/gateway && GATEWAY_WORKER_LOCK_ENABLED=false GATEWAY_WORKER_PROCESSING_DELAY=20ms \
		godotenv -f ../../env.local go run ./cmd/gateway

run_sender:
	@cd apps/gateway && godotenv -f ../../env.local go run ./cmd/sender

test:
	@cd apps/gateway && go test -race ./...

generate_gateway_openapi:
	@find $(OPENAPI_DIR) \( -name "*.yaml" -o -name "*.yml" \) -exec sh -c ' \
		for spec; do \
			base=$$(basename "$$spec" | sed "s/\.[^.]*$$//"); \
			output="./apps/gateway/internal/http/v1/$${base}_gen.go"; \
			echo "Generating $$output from $$spec"; \
			oapi-codegen -package "$$base" -generate types,server,strict-server "$$spec" > "$$output"; \
		done \
	' sh {} +
