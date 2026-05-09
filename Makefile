.PHONY: help setup build web-build run test clean clean-db migrate migrate-down migrate-version migrate-status dev lint fmt vet swagger

# Same default as internal/util/config.go
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

setup: ## Setup database and run migrations
	@echo "Setting up database..."
	@if [ -f setup.sh ]; then ./setup.sh; \
	elif [ -f setup.ps1 ]; then powershell -ExecutionPolicy Bypass -File setup.ps1; \
	else \
		echo "Creating database..."; \
		createdb cardgame 2>/dev/null || true; \
		$(MAKE) migrate; \
	fi

swagger: ## Regenerate OpenAPI docs (swagger/swagger.json, swagger/swagger.yaml)
	@go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g ./cmd/server/main.go -o ./swagger --parseDependency --parseInternal
	@echo "Swagger docs updated under ./swagger"

web-build: ## Build Vite frontend to web/dist (requires Node/npm)
	@echo "Building web client..."
	@cd web && (command -v npm >/dev/null 2>&1 || { echo "npm not found; install Node.js or build web manually"; exit 1; }) \
		&& (test -d node_modules || npm install) \
		&& npm run build
	@echo "Web build complete: web/dist"

build: web-build ## Build frontend and server binary
	@echo "Building server..."
	@go build -o server ./cmd/server
	@echo "Build complete: ./server"

run: ## Run the server (builds web if web/dist is missing; needs Node/npm)
	@if [ ! -f web/dist/index.html ]; then $(MAKE) web-build; fi
	@go run ./cmd/server

test: ## Run tests
	@go test ./...

clean: ## Clean build artifacts
	@rm -f server server.exe
	@rm -rf web/dist
	@lsof -t -i :8080 | xargs -r kill -9
	@echo "Clean complete"

clean-db: ## Clean database (drops all tables) - WARNING: This will delete all data!
	@echo "⚠️  WARNING: This will drop all tables in the database!"
	@echo "Dropping all tables..."
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS refresh_tokens CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS game_players CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS lobby CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS rounds CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS games CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS players CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS users CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS schema_migrations CASCADE;" 2>/dev/null || true
	@echo "✅ Database cleaned successfully"
	@echo "Run 'make migrate' to recreate tables"

migrate: ## Apply pending DB migrations (golang-migrate; needs migrate CLI on PATH)
	@command -v migrate >/dev/null 2>&1 || { echo "Install migrate: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; exit 1; }
	@echo "Running database migrations (DATABASE_URL)..."
	@migrate -path migrations -database "$(DATABASE_URL)" up
	@echo "✅ Migrations applied"

migrate-down: ## Roll back the last migration (golang-migrate)
	@command -v migrate >/dev/null 2>&1 || { echo "Install migrate: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; exit 1; }
	@migrate -path migrations -database "$(DATABASE_URL)" down 1

migrate-version: ## Show current migration version (golang-migrate)
	@command -v migrate >/dev/null 2>&1 || { echo "Install migrate: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; exit 1; }
	@migrate -path migrations -database "$(DATABASE_URL)" version

migrate-status: ## List tables (psql)
	@echo "Checking database schema..."
	@psql "$(DATABASE_URL)" -c "\dt" || echo "Database not accessible"

dev: ## Run in development mode with auto-reload (requires air: go install github.com/cosmtrek/air@latest)
	@if [ ! -f web/dist/index.html ]; then $(MAKE) web-build; fi
	@if command -v air > /dev/null; then \
		air; \
	else \
		echo "Air not installed. Install with: go install github.com/cosmtrek/air@latest"; \
		echo "Running without auto-reload..."; \
		go run ./cmd/server; \
	fi

lint: ## Run linter (requires golangci-lint)
	@if command -v golangci-lint > /dev/null; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not installed. Install with: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
	fi

fmt: ## Format Go code
	@echo "Formatting Go code..."
	@gofmt -s -w .
	@echo "✅ Formatting complete"

vet: ## Run go vet
	@echo "Running go vet..."
	@go vet ./...
	@echo "✅ Vet check complete"