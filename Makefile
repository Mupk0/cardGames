.PHONY: help setup build run test clean clean-db migrate migrate-up migrate-status dev lint fmt vet swagger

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
	@lsof -t -i :8080 | xargs -r kill -9
	@echo "Clean complete"

clean-db: ## Clean database (drops all tables) - WARNING: This will delete all data!
	@echo "⚠️  WARNING: This will drop all tables in the database!"
	@echo "Dropping all tables..."
	@psql -U postgres -d cardgame -c "DROP TABLE IF EXISTS game_players CASCADE;" 2>/dev/null || true
	@psql -U postgres -d cardgame -c "DROP TABLE IF EXISTS lobby CASCADE;" 2>/dev/null || true
	@psql -U postgres -d cardgame -c "DROP TABLE IF EXISTS rounds CASCADE;" 2>/dev/null || true
	@psql -U postgres -d cardgame -c "DROP TABLE IF EXISTS games CASCADE;" 2>/dev/null || true
	@psql -U postgres -d cardgame -c "DROP TABLE IF EXISTS players CASCADE;" 2>/dev/null || true
	@psql -U postgres -d cardgame -c "DROP TABLE IF EXISTS users CASCADE;" 2>/dev/null || true
	@echo "✅ Database cleaned successfully"
	@echo "Run 'make migrate' to recreate tables"

migrate: ## Run all database migrations
	@echo "Running database migrations..."
	@echo "📝 Running init.sql..."
	@psql -U postgres -d cardgame -f migrations/init.sql || echo "⚠️  init.sql migration failed or already applied"
	@echo "📝 Running add_game_players.sql..."
	@psql -U postgres -d cardgame -f migrations/add_game_players.sql || echo "⚠️  add_game_players.sql migration failed or already applied"
	@echo "📝 Running add_users.sql..."
	@psql -U postgres -d cardgame -f migrations/add_users.sql || echo "⚠️  add_users.sql migration failed or already applied"
	@echo "📝 Running add_refresh_tokens.sql..."
	@psql -U postgres -d cardgame -f migrations/add_refresh_tokens.sql || echo "⚠️  add_refresh_tokens.sql migration failed or already applied"
	@echo "📝 Running add_user_stats.sql..."
	@psql -U postgres -d cardgame -f migrations/add_user_stats.sql || echo "⚠️  add_user_stats.sql migration failed or already applied"
	@echo "📝 Running add_durak_support.sql..."
	@psql -U postgres -d cardgame -f migrations/add_durak_support.sql || echo "⚠️  add_durak_support.sql migration failed or already applied"
	@echo "📝 Running add_deck.sql..."
	@psql -U postgres -d cardgame -f migrations/add_deck.sql || echo "⚠️  add_deck.sql migration failed or already applied"
	@echo "📝 Running add_pending_attacks.sql..."
	@psql -U postgres -d cardgame -f migrations/add_pending_attacks.sql || echo "⚠️  add_pending_attacks.sql migration failed or already applied"
	@echo "📝 Running add_discarded_cards.sql..."
	@psql -U postgres -d cardgame -f migrations/add_discarded_cards.sql || echo "⚠️  add_discarded_cards.sql migration failed or already applied"
	@echo "📝 Running remove_max_rounds.sql..."
	@psql -U postgres -d cardgame -f migrations/remove_max_rounds.sql || echo "⚠️  remove_max_rounds.sql migration failed or already applied"
	@echo "📝 Running add_performance_indexes.sql..."
	@psql -U postgres -d cardgame -f migrations/add_performance_indexes.sql || echo "⚠️  add_performance_indexes.sql migration failed or already applied"
	@echo "📝 Running add_query_optimization.sql..."
	@psql -U postgres -d cardgame -f migrations/add_query_optimization.sql || echo "⚠️  add_query_optimization.sql migration failed or already applied"
	@echo "📝 Running add_turn_start_time.sql..."
	@psql -U postgres -d cardgame -f migrations/add_turn_start_time.sql || echo "⚠️  add_turn_start_time.sql migration failed or already applied"
	@echo "📝 Running add_trump_card.sql..."
	@psql -U postgres -d cardgame -f migrations/add_trump_card.sql || echo "⚠️  add_trump_card.sql migration failed or already applied"
	@echo "📝 Running add_auth_session_id.sql..."
	@psql -U postgres -d cardgame -f migrations/add_auth_session_id.sql || echo "⚠️  add_auth_session_id.sql migration failed or already applied"
	@echo "✅ All migrations completed"

migrate-up: migrate ## Alias for migrate

migrate-status: ## Check migration status (shows tables)
	@echo "Checking database schema..."
	@psql -U postgres -d cardgame -c "\dt" || echo "Database not accessible"

dev: ## Run in development mode with auto-reload (requires air: go install github.com/cosmtrek/air@latest)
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


