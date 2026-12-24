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
	"path/filepath"
	"syscall"
	"time"

	_ "github.com/Mupk0/cardsGo/swagger"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/Mupk0/cardsGo/internal/ws"

	httpSwagger "github.com/swaggo/http-swagger"
)

func main() {
	// Initialize structured logger first
	util.InitLogger()

	cfg := util.LoadConfig()

	util.SetTrustedProxies(cfg.TrustedProxies)
	auth.InitSecureCookies(cfg.HTTPSOnly)

	// Initialize JWT with secrets, TTLs, and key IDs for access tokens
	auth.InitJWT(auth.JWTOptions{
		CurrentSecret:  cfg.JWTSecret,
		PreviousSecret: cfg.JWTSecretPrevious,
		AccessTokenTTL: cfg.AccessTokenTTL,
		CurrentKeyID:   "current",
		PreviousKeyID:  "previous",
	})

	// Refresh token lifetime for opaque tokens
	auth.InitRefreshTTL(cfg.RefreshTokenTTL)

	// Initialize WebSocket upgrader with allowed origins
	ws.InitWebSocketUpgrader(cfg.AllowedOrigins)

	ws.InitWSIPConnLimit(cfg.WSMaxConnPerIP)

	// Initialize WebSocket configuration
	ws.InitWebSocketConfig(
		cfg.ReconnectGracePeriod,
		cfg.WebSocketWriteWait,
		cfg.WebSocketPongWait,
		cfg.WebSocketMaxMessageSize,
		cfg.TurnTimeoutDuration,
		cfg.WSMaxMessagesPerSec,
		cfg.WSMessageBurst,
	)
	util.LogInfo("WebSocket configuration initialized",
		"reconnect_grace_period", cfg.ReconnectGracePeriod,
		"write_wait", cfg.WebSocketWriteWait,
		"pong_wait", cfg.WebSocketPongWait,
		"max_message_size", cfg.WebSocketMaxMessageSize,
		"turn_timeout", cfg.TurnTimeoutDuration,
		"messages_per_sec", cfg.WSMaxMessagesPerSec,
		"message_burst", cfg.WSMessageBurst,
		"max_conn_per_ip", cfg.WSMaxConnPerIP,
		"trusted_proxies", cfg.TrustedProxies,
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

	// Start periodic matchmaking
	ws.StartMatchmaker()

	// Start game state cleanup goroutine
	ws.StartGameStateCleanup()

	// Delete expired refresh tokens periodically
	auth.StartRefreshTokenCleanup(appCtx)

	// Create rate limiters
	authRateLimiter := util.NewRateLimiter(5, time.Minute)     // register / login
	refreshRateLimiter := util.NewRateLimiter(30, time.Minute) // refresh endpoint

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

	refreshHandler := util.RateLimitMiddleware(refreshRateLimiter)(http.HandlerFunc(auth.RefreshHandler))
	mux.Handle("/api/refresh", refreshHandler)

	mux.Handle("/api/logout", util.RateLimitMiddleware(refreshRateLimiter)(http.HandlerFunc(auth.LogoutHandler)))

	// One-time tickets for opening a WebSocket from a browser
	ticketRateLimiter := util.NewRateLimiter(60, time.Minute)
	mux.Handle("/api/ws-ticket", util.RateLimitMiddleware(ticketRateLimiter)(http.HandlerFunc(ws.TicketHandler)))

	// WebSocket (will check auth in handler)
	mux.HandleFunc("/ws", ws.WebSocketHandler)

	mux.Handle("/", staticHandler("./web/dist"))

	// Apply middleware chain: SecurityHeaders -> RequestID -> MaxBodySize -> CORS
	handler := util.SecurityHeadersMiddleware(cfg.HTTPSOnly)(
		util.RequestIDMiddleware(
			util.MaxBodySizeMiddleware(cfg.MaxRequestBodySize)(
				util.CORSMiddleware(cfg.AllowedOrigins)(mux),
			),
		),
	)
	util.LogInfo("Max request body size configured",
		"max_body_size_bytes", cfg.MaxRequestBodySize,
		"max_body_size_mb", float64(cfg.MaxRequestBodySize)/(1024*1024))

	// Create HTTP server
	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: handler,
		// Slow clients must not hold connections forever. WebSockets are not affected: the deadlines are
		// removed when the connection is upgraded.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	// Graceful shutdown
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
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
		if err := ws.Shutdown(ctx); err != nil {
			util.LogError("WebSocket shutdown error", err)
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

	// ListenAndServe returns as soon as shutdown starts
	<-shutdownDone
	util.LogInfo("Server stopped")
}

// staticHandler serves the built web client. Without a build it explains what to do: the sources in web/
// do not work in a browser and must not be published together with node_modules.
func staticHandler(dir string) http.Handler {
	if st, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !st.IsDir() {
		return http.FileServer(http.Dir(dir))
	}
	util.LogWarn("The web client is not built: run `make web-build` and restart the server", "dir", dir)
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "The web client is not built. Run `make web-build` and restart the server.", http.StatusServiceUnavailable)
	})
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
