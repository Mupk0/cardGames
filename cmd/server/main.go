// Package main is the entry point for the card game server.
//
//	@title						Card game API
//	@version					1.0
//	@description				HTTP API for registration, login, and health. Gameplay is real-time over WebSocket at /ws (JWT required).\n\n**WebSocket:** see `docs/websocket_messages.md` in the repository for full client/server message formats and field rules.
//	@contact.name				API Support
//	@license.name				MIT
//	@host						localhost:8080
//	@BasePath					/
//	@schemes					http https
//
//	@tag.name					health
//	@tag.description			Liveness and database connectivity
//
//	@tag.name					auth
//	@tag.description			Registration and login (JWT issuance)
//
//go:generate go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g ./main.go -o ../../swagger --parseDependency --parseInternal
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/example/cardgame-backend/swagger"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/example/cardgame-backend/internal/ws"

	httpSwagger "github.com/swaggo/http-swagger"
)

func main() {
	// Initialize structured logger first
	util.InitLogger()

	cfg := util.LoadConfig()

	// Initialize JWT with secret from config
	auth.InitJWT(cfg.JWTSecret)

	// Initialize WebSocket upgrader with allowed origins
	ws.InitWebSocketUpgrader(cfg.AllowedOrigins)

	// Initialize WebSocket configuration
	ws.InitWebSocketConfig(
		cfg.ReconnectGracePeriod,
		cfg.WebSocketWriteWait,
		cfg.WebSocketPongWait,
		cfg.WebSocketMaxMessageSize,
		cfg.TurnTimeoutDuration,
	)
	util.LogInfo("WebSocket configuration initialized",
		"reconnect_grace_period", cfg.ReconnectGracePeriod,
		"write_wait", cfg.WebSocketWriteWait,
		"pong_wait", cfg.WebSocketPongWait,
		"max_message_size", cfg.WebSocketMaxMessageSize,
		"turn_timeout", cfg.TurnTimeoutDuration,
	)

	// Initialize database
	db.InitDB(cfg.DatabaseURL)

	// Initialize database query timeout
	db.InitQueryTimeout(cfg.QueryTimeout)
	util.LogInfo("Database query timeout configured", "timeout", cfg.QueryTimeout)

	prepCtx, prepCancel := context.WithTimeout(context.Background(), 15*time.Second)
	if err := db.PrepareStatements(prepCtx); err != nil {
		prepCancel()
		util.LogError("Failed to prepare database statements", err)
		os.Exit(1)
	}
	prepCancel()
	defer db.ClosePreparedStatements()
	util.LogInfo("Database prepared statements ready")

	// Reset all connections on server startup
	if err := db.ResetAllConnections(); err != nil {
		util.LogWarn("Failed to reset connections", "error", err)
	}

	appCtx, appStop := context.WithCancel(context.Background())
	defer appStop()
	ws.InitAppContext(appCtx)

	// Start turn timeout checker
	ws.StartTurnTimeoutChecker()

	// Start game state cleanup goroutine
	ws.StartGameStateCleanup()

	// Create rate limiters
	authRateLimiter := util.NewRateLimiter(5, time.Minute) // 5 requests per minute for auth endpoints

	mux := http.NewServeMux()

	// OpenAPI/Swagger UI (generated spec: swagger/swagger.json)
	mux.Handle("/swagger/", httpSwagger.WrapHandler)

	// Health check endpoint
	mux.HandleFunc("/health", healthCheckHandler)

	// Public auth endpoints with rate limiting
	authHandler := util.RateLimitMiddleware(authRateLimiter)(http.HandlerFunc(auth.RegisterHandler))
	mux.Handle("/api/register", authHandler)

	loginHandler := util.RateLimitMiddleware(authRateLimiter)(http.HandlerFunc(auth.LoginHandler))
	mux.Handle("/api/login", loginHandler)

	// WebSocket (will check auth in handler)
	mux.HandleFunc("/ws", ws.WebSocketHandler)

	// Serve static web client files
	fs := http.FileServer(http.Dir("./web"))
	mux.Handle("/", fs)

	// Apply middleware chain: RequestID -> MaxBodySize -> CORS
	handler := util.RequestIDMiddleware(
		util.MaxBodySizeMiddleware(cfg.MaxRequestBodySize)(
			util.CORSMiddleware(cfg.AllowedOrigins)(mux),
		),
	)
	util.LogInfo("Max request body size configured",
		"max_body_size_bytes", cfg.MaxRequestBodySize,
		"max_body_size_mb", float64(cfg.MaxRequestBodySize)/(1024*1024))

	// Create HTTP server
	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: handler,
	}

	// Graceful shutdown
	go func() {
		sigint := make(chan os.Signal, 1)
		signal.Notify(sigint, os.Interrupt, syscall.SIGTERM)
		<-sigint

		util.LogInfo("Shutting down server...")
		appStop()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			util.LogError("Server shutdown error", err)
		}
	}()

	util.LogInfo("Server starting",
		"addr", cfg.HTTPAddr,
		"allowed_origins", cfg.AllowedOrigins,
		"max_body_size", cfg.MaxRequestBodySize,
	)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		util.LogError("Server failed to start", err)
		os.Exit(1)
	}

	util.LogInfo("Server stopped")
}

// healthCheckHandler provides a health check endpoint for monitoring.
//
//	@Summary		Health check
//	@Description	Returns 200 with body `ok` if the database is reachable; 503 otherwise.
//	@Tags			health
//	@Produce		plain
//	@Success		200	{string}	string	"ok"
//	@Failure		503	{string}	string	"unhealthy: database connection failed"
//	@Router			/health [get]
func healthCheckHandler(w http.ResponseWriter, _ *http.Request) {
	// Check database connection
	if err := db.Conn.Ping(); err != nil {
		http.Error(w, "unhealthy: database connection failed", http.StatusServiceUnavailable)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, err := w.Write([]byte("ok"))
	if err != nil {
		util.LogError("Server failed to write", err)
		return
	}
}
