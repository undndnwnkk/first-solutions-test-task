# Load variables from .env (if present) and export them to every command,
# so `make run-api` works without extra tools like godotenv.
-include .env
export

# ".exe" on Windows, empty elsewhere.
EXE := $(shell go env GOEXE)
BIN_DIR := bin

.PHONY: help fmt lint tidy test build run-api run-worker clean

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

fmt: ## Format code (gofmt + goimports)
	golangci-lint fmt

lint: ## Run linters, including the formatting check
	golangci-lint run ./...

tidy: ## Sync go.mod and go.sum with the code
	go mod tidy

test: ## Run unit tests
	go test -count=1 ./...

build: ## Build binaries into ./bin
	go build -o $(BIN_DIR)/api$(EXE) ./cmd/api
	go build -o $(BIN_DIR)/worker$(EXE) ./cmd/worker

run-api: ## Run the HTTP API
	go run ./cmd/api

run-worker: ## Run the price collector worker
	go run ./cmd/worker

clean: ## Remove build artifacts
	rm -rf $(BIN_DIR) coverage.out
