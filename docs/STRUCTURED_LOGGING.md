# Structured Logging Implementation

This document tracks the migration from standard `log` package to structured logging using `slog`.

## Implementation Status

- ✅ Created `internal/util/logger.go` with structured logging utilities
- ✅ Updated `cmd/server/main.go` to use structured logging
- ✅ Updated `internal/db/db.go` to use structured logging
- 🔄 In progress: Updating `internal/ws/ws.go` and other files

## Usage

### Basic Logging
```go
util.LogInfo("Server starting", "addr", cfg.HTTPAddr)
util.LogError("Database connection failed", err, "dsn", dsn)
util.LogWarn("Rate limit exceeded", "ip", ip)
util.LogDebug("Processing request", "request_id", requestID)
```

### With Context
```go
logger := util.WithContext(r.Context())
logger.Info("Request processed", "status", 200)
```

### With Fields
```go
logger := util.WithFields("player_id", playerID, "game_id", gameID)
logger.Info("Player joined game")
```

## Log Levels

- **Error**: For errors that need attention
- **Warn**: For warnings that might need attention
- **Info**: For informational messages (default)
- **Debug**: For debug messages (can be enabled via log level)

## Output Format

- **Development**: Text format (human-readable)
- **Production**: JSON format (for log aggregation tools)

