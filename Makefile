.PHONY: hooks release alerts-check game-log messages screenshots readme-images share-image icons test-e2e load-test vuln swagger-check help setup build run test test-random test-integration clean clean-db migrate migrate-down migrate-version migrate-status dev lint fmt fmt-check vet mod-verify go-build-check go-verify swagger web-build web-lint web-test web-verify

# Same default as internal/util/config.go
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable

# Go packages for test/vet
GO_PKGS ?= ./cmd/... ./internal/...

# golang-migrate CLI via go run (no global `migrate` install required; needs network on first run)
MIGRATE_PKG = github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
MIGRATE_CLI ?= go run -tags postgres $(MIGRATE_PKG)

# The only place with the version: CI runs `make lint` too
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

setup: ## Setup database and run migrations
	@echo "Setting up database..."
	@if [ -f setup.sh ]; then ./setup.sh; \
	elif [ -f setup.ps1 ]; then powershell -ExecutionPolicy Bypass -File setup.ps1; \
	else \
		echo "Creating database..."; \
		createdb cardgame 2>/dev/null || true; \
		$(MAKE) migrate; \
	fi

hooks: ## Turn on the git hooks of the project, once per clone: no pushes to master
	@git config core.hooksPath .githooks
	@echo "Git hooks are on: .githooks"

swagger: ## Regenerate OpenAPI docs (swagger/swagger.json, swagger/swagger.yaml)
	@go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g ./cmd/server/main.go -o ./swagger --parseDependency --parseInternal
	@echo "Swagger docs updated under ./swagger"

swagger-check: swagger ## Fail if the committed OpenAPI docs are out of date
	@git diff --exit-code -- swagger || { echo "Run 'make swagger' and commit the result"; exit 1; }

messages: ## Regenerate the types of the WebSocket messages, Go and TypeScript, from schema/websocket.json
	@go run ./cmd/wsgen
	@echo "Message types updated"

WEB_NPM_CHECK = cd web && (command -v npm >/dev/null 2>&1 || { echo "npm not found; install Node.js or run commands in web/ manually"; exit 1; })

web-build: ## Build Vite frontend to web/dist (requires Node/npm)
	@echo "Building web client..."
	@$(WEB_NPM_CHECK) \
		&& (test -d node_modules || npm install) \
		&& npm run build
	@echo "Web build complete: web/dist"

web-lint: ## ESLint for web/ (npm ci + npm run lint)
	@echo "Linting web client..."
	@$(WEB_NPM_CHECK) && npm ci && npm run lint
	@echo "Web lint complete"

web-test: ## Vitest for web/ (npm ci + npm run test)
	@echo "Testing web client..."
	@$(WEB_NPM_CHECK) && npm ci && npm run test
	@echo "Web tests complete"

web-verify: ## npm ci once, then types + lint + tests + build (used in CI)
	@echo "Verifying web client (types, lint, tests, build)..."
	@$(WEB_NPM_CHECK) && npm ci && npm run typecheck && npm run lint && npm run test && npm run build
	@echo "Web verify complete"

build: web-build ## Build frontend and server binary
	@echo "Building server..."
	@go build -o server ./cmd/server
	@echo "Build complete: ./server"

# RELEASE_VERSION is set by deploy.yml; without it the release is named by its commit
RELEASE_GO = CGO_ENABLED=0 GOOS=linux GOARCH=amd64

release: web-build ## release.tar.gz for a server without Docker: Linux, amd64 (docs/DEPLOYMENT.md)
	@rm -rf build && mkdir -p build/release/web
	@$(RELEASE_GO) go build -trimpath -ldflags="-s -w" -o build/release/server ./cmd/server
	@GOMODCACHE="$$(go env GOMODCACHE)" GOPATH="$(CURDIR)/build/go" $(RELEASE_GO) \
		go install -trimpath -ldflags="-s -w" -tags postgres $(MIGRATE_PKG)
	@find build/go/bin -type f -name migrate -exec mv {} build/release/ \;
	@cp -R migrations build/release/ && cp -R web/dist build/release/web/
	@git log -1 --format='$(if $(RELEASE_VERSION),$(RELEASE_VERSION) %h,%h %s)' > build/release/VERSION
	@COPYFILE_DISABLE=1 tar -czf release.tar.gz -C build/release .
	@rm -rf build
	@echo "Release: release.tar.gz"

run: ## Run the server
	@go run ./cmd/server

test: ## Run Go tests with the race detector, which needs a C compiler (cmd + internal; skips integration tag by default)
	@go test -race $(GO_PKGS) -count=1

RANDOM_GAMES ?= 2000
test-random: ## Thousands of random games of every kind (RANDOM_GAMES=10000 for more)
	@RANDOM_GAMES=$(RANDOM_GAMES) go test -count=1 -run TestRandomGames ./internal/games

test-integration: ## Integration tests with -tags integration and the race detector (needs DATABASE_URL; run migrate first)
	@go test -race -tags integration -count=1 ./internal/db/... ./internal/auth/... ./internal/play/... ./internal/store/... ./internal/ws/...

E2E_ARGS ?=

test-e2e: web-build ## Browser tests (needs PostgreSQL in DATABASE_URL and psql; once: cd web && npx playwright install chromium webkit)
	@cd web && DATABASE_URL="$(DATABASE_URL)" npm run test:e2e -- $(E2E_ARGS)

DEVICES ?=

share-image: ## The picture that messengers show next to a link, web/public/share.jpg (needs Chromium)
	@cd web && node scripts/share-image.mjs

icons: ## The icons of the app in all sizes, from web/src/assets/icon.svg (needs Chromium)
	@cd web && node scripts/icons.mjs

screenshots: web-build ## Pictures of all screens in screenshots/ (DATABASE_URL: any database, it is not changed; DEVICES=mobile for one kind)
	@cd web && DATABASE_URL="$(DATABASE_URL)" node scripts/screenshots.mjs $(DEVICES)

readme-images: web-build ## The same in English, with smaller copies in docs/images/ for README.md
	@cd web && DATABASE_URL="$(DATABASE_URL)" README_IMAGES=1 node scripts/screenshots.mjs

LOAD_ARGS ?= -players 40 -duration 30s

load-test: ## Simulated players against a running server started with TRUST_PROXY=1 on a disposable database
	@go run ./cmd/loadtest $(LOAD_ARGS)

clean: ## Clean build artifacts
	@rm -f server server.exe
	@lsof -t -i :8080 | xargs -r kill -9
	@echo "Clean complete"

clean-db: ## Clean database (drops all tables) - WARNING: This will delete all data!
	@echo "⚠️  WARNING: This will drop all tables in the database!"
	@echo "Dropping all tables..."
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS refresh_tokens CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS password_resets CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS game_events CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS game_players CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS lobby CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS invites CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS games CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS players CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS ratings CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS users CASCADE;" 2>/dev/null || true
	@psql "$(DATABASE_URL)" -c "DROP TABLE IF EXISTS schema_migrations CASCADE;" 2>/dev/null || true
	@echo "✅ Database cleaned successfully"
	@echo "Run 'make migrate' to recreate tables"

migrate: ## Apply pending DB migrations (golang-migrate via go run)
	@echo "Running database migrations (DATABASE_URL)..."
	@$(MIGRATE_CLI) -path migrations -database "$(DATABASE_URL)" up
	@echo "✅ Migrations applied"

migrate-down: ## Roll back the last migration (golang-migrate)
	@$(MIGRATE_CLI) -path migrations -database "$(DATABASE_URL)" down 1

migrate-version: ## Show current migration version (golang-migrate)
	@$(MIGRATE_CLI) -path migrations -database "$(DATABASE_URL)" version

migrate-status: ## List tables (psql)
	@echo "Checking database schema..."
	@psql "$(DATABASE_URL)" -c "\dt" || echo "Database not accessible"

# The checks need no real secrets, but Compose refuses to work without them
MONITORING_COMPOSE = POSTGRES_PASSWORD=x JWT_SECRET=x TELEGRAM_BOT_TOKEN=x TELEGRAM_CHAT_ID=1 HEARTBEAT_URL=http://localhost \
	docker compose -f compose.yaml -f compose.monitoring.yaml

alerts-check: ## Check the configuration of the monitoring and test the alert rules (needs Docker)
	@$(MONITORING_COMPOSE) run --rm --no-deps -T --entrypoint promtool prometheus check config /etc/prometheus/prometheus.yml
	@$(MONITORING_COMPOSE) run --rm --no-deps -T --entrypoint promtool prometheus test rules /etc/prometheus/alerts_test.yml
	@$(MONITORING_COMPOSE) run --rm --no-deps -T --entrypoint amtool alertmanager check-config /etc/alertmanager/alertmanager.yml

game-log: ## Everything that happened in a game, with the hands: make game-log GAME=<id>
	@test -n "$(GAME)" || { echo "Usage: make game-log GAME=<id>"; exit 1; }
	@psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -v game="$(GAME)" -f deploy/game-log.sql

dev: ## Run in development mode with auto-reload (requires air: go install github.com/air-verse/air@latest)
	@if command -v air > /dev/null; then \
		air; \
	else \
		echo "Air not installed. Install with: go install github.com/air-verse/air@latest"; \
		echo "Running without auto-reload..."; \
		go run ./cmd/server; \
	fi

lint: ## Run golangci-lint (pinned via go run), with and without integration tests
	@$(GOLANGCI_LINT) run ./...
	@$(GOLANGCI_LINT) run --build-tags integration ./...

vuln: ## Look for known vulnerabilities in the code, modules and the Go version in use
	@go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

fmt: ## Format Go code
	@echo "Formatting Go code..."
	@gofmt -s -w .
	@echo "✅ Formatting complete"

fmt-check: ## Fail if gofmt would change Go sources under cmd, internal, swagger
	@files=$$(gofmt -l cmd internal swagger 2>/dev/null); \
	if [ -n "$$files" ]; then echo "gofmt needed on:"; echo "$$files"; exit 1; fi
	@echo "✅ gofmt check passed"

vet: ## Run go vet
	@echo "Running go vet..."
	@go vet $(GO_PKGS)
	@echo "✅ Vet check complete"

mod-verify: ## Verify go.sum against module downloads
	@go mod verify
	@echo "✅ go mod verify passed"

go-build-check: ## Compile server (pulls in swagger and internal packages)
	@go build -o /dev/null ./cmd/server
	@echo "✅ go build ./cmd/server passed"

go-verify: fmt-check mod-verify vet lint test go-build-check ## CI-style Go checks (fmt, modules, vet, lint, tests, compile)
	@echo "✅ go-verify complete"