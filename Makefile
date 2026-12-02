-include .env
export

EXE := $(shell go env GOEXE)
BIN_DIR := bin
MIGRATIONS_DIR := migrations

.PHONY: help fmt lint tidy tidy-check test test-integration build check run-api run-worker clean up down reset logs docs openapi-lint infra-up migrate-create migrate-up migrate-down

help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

fmt: ## Format code (gofmt + goimports)
	golangci-lint fmt

lint: ## Run linters, including the formatting check
	golangci-lint run ./...

tidy: ## Sync go.mod and go.sum with the code
	go mod tidy

tidy-check:
	go mod tidy -diff

test: ## Run unit tests
	go test -count=1 ./...

test-integration: migrate-up
	go test -tags=integration -count=1 ./internal/repository/...

check: lint tidy-check test build

build: ## Build binaries into ./bin
	go build -o $(BIN_DIR)/api$(EXE) ./cmd/api
	go build -o $(BIN_DIR)/worker$(EXE) ./cmd/worker

run-api: ## Run the HTTP API
	go run ./cmd/api

run-worker: ## Run the price collector worker
	go run ./cmd/worker

clean: ## Remove build artifacts
	rm -rf $(BIN_DIR) coverage.out

up: ## Build images and start the whole stack in Docker
	docker compose up -d --build

down: ## Stop all containers
	docker compose --profile docs down

reset: ## Stop all containers and remove volumes
	docker compose --profile docs down -v

logs: ## Follow api and worker logs
	docker compose logs -f api worker

docs: ## Open API docs in Swagger UI on http://localhost:8081
	docker compose --profile docs up -d swagger-ui

openapi-lint: ## Validate api/openapi.yaml
	docker compose run --rm openapi-lint

infra-up:
	docker compose up -d db redis

migrate-create:
	$(if $(name),,$(error usage: make migrate-create name=create_prices))
	goose -dir $(MIGRATIONS_DIR) -s create $(name) sql

migrate-up:
	goose -dir $(MIGRATIONS_DIR) postgres "$(POSTGRES_DSN)" up

migrate-down:
	goose -dir $(MIGRATIONS_DIR) postgres "$(POSTGRES_DSN)" down
