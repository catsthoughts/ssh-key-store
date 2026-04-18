.PHONY: help build run test clean migrate-up migrate-down docker-build docker-run proto keyctl sec vuln audit

# Variables
BINARY_NAME=ssh-key-store
CMD_DIR=cmd/server
KEYCTL_BINARY=keyctl
KEYCTL_CMD_DIR=cmd/keyctl
GO_FILES=$(shell find . -name '*.go' | grep -v vendor)
VERSION?=0.1.0
DOCKER_IMAGE?=ssh-key-store

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-15s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the binary for current OS/Arch
	@echo "Building $(BINARY_NAME)..."
	@go build -o bin/$(BINARY_NAME) $(CMD_DIR)

keyctl: ## Build the keyctl CLI (bin/keyctl)
	@echo "Building $(KEYCTL_BINARY)..."
	@go build -o bin/$(KEYCTL_BINARY) ./$(KEYCTL_CMD_DIR)

run: build ## Build and run the server
	@echo "Running $(BINARY_NAME)..."
	@bin/$(BINARY_NAME)

test: ## Run all tests
	@echo "Running tests..."
	@go test -v -race ./...

test-coverage: ## Run tests with coverage
	@go test -v -race -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html

clean: ## Clean build artifacts
	@echo "Cleaning..."
	@rm -rf bin/
	@rm -f coverage.out coverage.html

deps: ## Download dependencies
	@go mod download
	@go mod tidy

lint: ## Run linter
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed. Install with: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
		exit 1; \
	fi

fmt: ## Format code
	@go fmt ./...

vet: ## Run go vet
	@go vet ./...

migrate-up: ## Run database migrations up
	@echo "Running migrations..."
	@go run $(CMD_DIR) migrate up

migrate-down: ## Run database migrations down
	@go run $(CMD_DIR) migrate down

migrate-fresh: ## Drop and recreate all tables (CAUTION)
	@echo "Dropping and recreating all tables..."
	@go run $(CMD_DIR) migrate fresh

docker-build: ## Build Docker image
	@echo "Building Docker image..."
	@docker build -t $(DOCKER_IMAGE):$(VERSION) .
	@docker build -t $(DOCKER_IMAGE):latest .

docker-run: ## Run Docker container
	@echo "Running Docker container..."
	@docker-compose up -d

docker-stop: ## Stop Docker container
	@docker-compose down

docker-clean: ## Remove Docker containers and images
	@docker-compose down -v
	@docker rmi $(DOCKER_IMAGE):$(VERSION) $(DOCKER_IMAGE):latest || true

# Development helpers
dev: ## Run with air reload (if installed)
	@if command -v air >/dev/null 2>&1; then \
		air; \
	else \
		echo "air not installed. Install with: go install github.com/air-verse/air@latest"; \
		exit 1; \
	fi

proto: ## Generate protobuf files (if needed)
	@echo "Generating protobuf..."
	@protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/**/*.proto

# Security scans
sec: ## Run static security scan (gosec)
	@if command -v gosec >/dev/null 2>&1; then \
		gosec ./...; \
	else \
		echo "gosec not installed. Install with: go install github.com/securego/gosec/v2/cmd/gosec@latest"; \
		exit 1; \
	fi

vuln: ## Check dependencies for known vulnerabilities (govulncheck)
	@if command -v govulncheck >/dev/null 2>&1; then \
		govulncheck ./...; \
	else \
		echo "govulncheck not installed. Install with: go install golang.org/x/vuln/cmd/govulncheck@latest"; \
		exit 1; \
	fi

audit: vet lint sec vuln ## Run the full security audit toolchain

# All-in-one
all: deps fmt vet lint test build ## Full build pipeline
	@echo "Build complete: bin/$(BINARY_NAME)"