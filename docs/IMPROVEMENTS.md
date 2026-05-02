# Project Improvement Recommendations

This document outlines recommended improvements for the card game project, organized by priority and category.

## 🔴 High Priority - Security

### 1. CORS Configuration
**Current Issue:** `CheckOrigin` allows all origins (`return true`)

**Recommendation:**
```go
// In cmd/server/main.go
var allowedOrigins = []string{
    "http://localhost:8080",
    "https://yourdomain.com",
}

func corsMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        origin := r.Header.Get("Origin")
        if contains(allowedOrigins, origin) {
            w.Header().Set("Access-Control-Allow-Origin", origin)
        }
        // ... rest of middleware
    })
}
```

### 2. JWT Secret Management
**Current Issue:** Default JWT secret in code

**Recommendation:**
- Require `JWT_SECRET` environment variable in production
- Use strong random secrets (minimum 32 characters)
- Add validation in `LoadConfig()`:
```go
jwtSecret := os.Getenv("JWT_SECRET")
if jwtSecret == "" {
    panic("JWT_SECRET environment variable is required")
}
if len(jwtSecret) < 32 {
    panic("JWT_SECRET must be at least 32 characters")
}
```

### 3. Input Validation
**Current Issue:** Limited validation on WebSocket messages

**Recommendation:**
- Add validation for card format (e.g., regex: `^[2-9AJQK]0?[SHDC]$`)
- Validate game IDs (UUID format)
- Sanitize username inputs (length, characters)
- Add max length limits for all string inputs

### 4. Rate Limiting
**Recommendation:**
- Add rate limiting middleware for `/api/register` and `/api/login`
- Limit WebSocket connection attempts per IP
- Consider using `golang.org/x/time/rate` or `github.com/ulule/limiter`

## 🟡 Medium Priority - Code Quality

### 5. Structured Logging
**Current Issue:** Using standard `log` package

**Recommendation:**
Replace with structured logging:
```go
import "github.com/rs/zerolog/log"

log.Info().
    Str("player_id", playerID).
    Str("game_id", gameID).
    Msg("Player joined game")
```

### 6. Type Safety for Game Phases
**Current Issue:** Using string literals for phases

**Recommendation:**
```go
type GamePhase string

const (
    PhaseAttack  GamePhase = "attack"
    PhaseDefend  GamePhase = "defend"
    PhasePickup  GamePhase = "pickup"
    PhaseFinished GamePhase = "finished"
)
```

### 7. Error Wrapping
**Current Issue:** Some errors don't provide context

**Recommendation:**
Always wrap errors with context:
```go
if err != nil {
    return fmt.Errorf("failed to save game %s: %w", gameID, err)
}
```

### 8. Context Usage
**Recommendation:**
- Add `context.Context` to database operations
- Use context for request cancellation
- Add timeout contexts for database queries

### 9. Configuration Management
**Recommendation:**
Move hardcoded values to config:
```go
type Config struct {
    DatabaseURL          string
    HTTPAddr            string
    JWTSecret           string
    ReconnectGracePeriod time.Duration
    MinHandSize         int
    InitialCardsPerPlayer int
    // ... other configs
}
```

## 🟢 Low Priority - Enhancements

### 10. Testing
**Recommendation:**
- Add unit tests for game logic (`internal/game/`)
- Add integration tests for WebSocket handlers
- Add tests for authentication flows
- Target: >70% code coverage

### 11. Database Indexes
**Recommendation:**
Add indexes for frequently queried columns:
```sql
CREATE INDEX idx_games_finished ON games(finished) WHERE finished = false;
CREATE INDEX idx_game_players_game_id ON game_players(game_id);
CREATE INDEX idx_lobby_ready ON lobby(ready) WHERE ready = true;
```

### 12. Graceful Shutdown
**Recommendation:**
Implement graceful shutdown:
```go
func main() {
    // ... setup code
    
    srv := &http.Server{
        Addr:    cfg.HTTPAddr,
        Handler: handler,
    }
    
    // Graceful shutdown
    go func() {
        sigint := make(chan os.Signal, 1)
        signal.Notify(sigint, os.Interrupt, syscall.SIGTERM)
        <-sigint
        
        ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
        defer cancel()
        
        if err := srv.Shutdown(ctx); err != nil {
            log.Printf("Server shutdown error: %v", err)
        }
    }()
    
    log.Fatal(srv.ListenAndServe())
}
```

### 13. Metrics and Monitoring
**Recommendation:**
- Add Prometheus metrics (active connections, games, requests)
- Add health check endpoint (`/health`)
- Monitor database connection pool usage

### 14. Frontend Improvements
**Recommendation:**
- Add error boundaries for WebSocket failures
- Implement retry logic with exponential backoff
- Add loading states for async operations
- Improve accessibility (ARIA labels, keyboard navigation)
- Add input validation on frontend before sending to server

### 15. Documentation
**Recommendation:**
- Add API documentation (OpenAPI/Swagger)
- Document WebSocket message formats
- Add architecture diagrams
- Document deployment process

### 16. Code Organization
**Recommendation:**
- Consider separating WebSocket message handlers into separate files
- Create interfaces for database operations (easier testing)
- Extract game rules into a separate package

### 17. Performance Optimizations
**Recommendation:**
- Cache user lookups (with TTL)
- Batch database updates when possible
- Consider Redis for session management
- Optimize game state serialization

### 18. Migration Management
**Recommendation:**
- Use a migration tool (e.g., `golang-migrate/migrate`)
- Add migration versioning
- Add rollback support

## 📋 Quick Wins (Easy to Implement)

1. **Add health check endpoint:**
```go
mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
    if err := db.Conn.Ping(); err != nil {
        http.Error(w, "unhealthy", http.StatusServiceUnavailable)
        return
    }
    w.WriteHeader(http.StatusOK)
    w.Write([]byte("ok"))
})
```

2. **Add request ID middleware** for tracing:
```go
func requestIDMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        id := uuid.New().String()
        w.Header().Set("X-Request-ID", id)
        ctx := context.WithValue(r.Context(), "request_id", id)
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

3. **Add card format validation:**
```go
var cardRegex = regexp.MustCompile(`^[2-9AJQK]0?[SHDC]$`)

func validateCard(card string) bool {
    return cardRegex.MatchString(card)
}
```

4. **Add username validation:**
```go
func validateUsername(username string) error {
    if len(username) < 3 || len(username) > 20 {
        return fmt.Errorf("username must be 3-20 characters")
    }
    if !regexp.MustCompile(`^[a-zA-Z0-9_]+$`).MatchString(username) {
        return fmt.Errorf("username can only contain letters, numbers, and underscores")
    }
    return nil
}
```

## 🎯 Priority Order

1. **Security fixes** (CORS, JWT secret, input validation)
2. **Error handling improvements** (structured logging, error wrapping)
3. **Testing** (unit tests, integration tests)
4. **Code quality** (type safety, context usage)
5. **Performance** (indexes, caching)
6. **Documentation** (API docs, architecture)
7. **Enhancements** (monitoring, graceful shutdown)

## 📝 Notes

- Start with security fixes as they're critical for production
- Testing should be added incrementally alongside new features
- Consider using `golangci-lint` for code quality checks
- Set up CI/CD pipeline for automated testing and deployment

