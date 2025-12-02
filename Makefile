.PHONY: help setup build run test clean migrate

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-15s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

setup: ## Setup database and run migrations
	@echo "Setting up database..."
	@if [ -f setup.sh ]; then ./setup.sh; \
	elif [ -f setup.ps1 ]; then powershell -ExecutionPolicy Bypass -File setup.ps1; \
	else \
		echo "Creating database..."; \
		createdb cardgame 2>/dev/null || true; \
		echo "Running migrations..."; \
		psql -U postgres -d cardgame -f migrations/init.sql; \
	fi

build: ## Build the server binary
	@echo "Building server..."
	@go build -o server ./cmd/server
	@echo "Build complete: ./server"

run: ## Run the server
	@go run ./cmd/server

test: ## Run tests
	@go test ./...

clean: ## Clean build artifacts
	@rm -f server server.exe
	@echo "Clean complete"

migrate: ## Run database migrations
	@echo "Running migrations..."
	@psql -U postgres -d cardgame -f migrations/init.sql

dev: ## Run in development mode with auto-reload (requires air: go install github.com/cosmtrek/air@latest)
	@if command -v air > /dev/null; then \
		air; \
	else \
		echo "Air not installed. Install with: go install github.com/cosmtrek/air@latest"; \
		echo "Running without auto-reload..."; \
		go run ./cmd/server; \
	fi


