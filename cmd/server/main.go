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
	"bytes"
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "github.com/Mupk0/cardGames/swagger"

	"github.com/Mupk0/cardGames/internal/auth"
	"github.com/Mupk0/cardGames/internal/clienterrors"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/history"
	"github.com/Mupk0/cardGames/internal/leaderboard"
	"github.com/Mupk0/cardGames/internal/mail"
	"github.com/Mupk0/cardGames/internal/store"
	"github.com/Mupk0/cardGames/internal/tasks"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
	"github.com/Mupk0/cardGames/internal/ws"

	httpSwagger "github.com/swaggo/http-swagger"
)

func main() {
	// Initialize structured logger first
	util.InitLogger()

	cfg := util.LoadConfig()

	util.SetTrustedProxies(cfg.TrustedProxies)

	// Initialize JWT with secrets, TTLs, and key IDs for access tokens
	jwt, err := auth.NewJWTService(auth.JWTOptions{
		CurrentSecret:  cfg.JWTSecret,
		PreviousSecret: cfg.JWTSecretPrevious,
		AccessTokenTTL: cfg.AccessTokenTTL,
		CurrentKeyID:   "current",
		PreviousKeyID:  "previous",
	})
	if err != nil {
		util.LogError("Invalid JWT configuration", err)
		os.Exit(1)
	}

	util.LogInfo("WebSocket configuration initialized",
		"write_wait", cfg.WebSocketWriteWait,
		"pong_wait", cfg.WebSocketPongWait,
		"max_message_size", cfg.WebSocketMaxMessageSize,
		"turn_timeout", cfg.TurnTimeoutDuration,
		"messages_per_sec", cfg.WSMaxMessagesPerSec,
		"message_burst", cfg.WSMessageBurst,
		"max_conn_per_ip", cfg.WSMaxConnPerIP,
		"trusted_proxies", cfg.TrustedProxies,
	)

	// Before the database, so that its queries are measured
	telemetryShutdown, err := telemetry.Setup(context.Background())
	if err != nil {
		util.LogError("Invalid telemetry configuration", err)
		os.Exit(1)
	}

	openCtx, openCancel := context.WithTimeout(context.Background(), 15*time.Second)
	database, err := db.Open(openCtx, cfg.DatabaseURL, db.Options{
		MaxOpenConns:    cfg.DBMaxOpenConns,
		MaxIdleConns:    cfg.DBMaxIdleConns,
		ConnMaxLifetime: cfg.DBConnMaxLifetime,
		QueryTimeout:    cfg.QueryTimeout,
	})
	openCancel()
	if err != nil {
		util.LogError("Failed to initialize the database", err)
		os.Exit(1)
	}
	defer func() { _ = database.Close() }()
	util.LogInfo("Database connection established",
		"max_open_connections", cfg.DBMaxOpenConns,
		"max_idle_connections", cfg.DBMaxIdleConns,
		"conn_max_lifetime", cfg.DBConnMaxLifetime,
		"query_timeout", cfg.QueryTimeout,
	)
	accounts := auth.NewAccounts(database, cfg.RefreshTokenTTL)

	// The lobby lists connected players, and nobody is connected yet
	if err := database.ClearLobby(context.Background()); err != nil {
		util.LogWarn("Failed to clear the lobby", "error", err)
	}

	// Before the workers: they would end the turns that have expired while the server was down
	if n, err := database.RestartTurns(context.Background()); err != nil {
		util.LogWarn("Failed to restart the turns of active games", "error", err)
	} else if n > 0 {
		util.LogInfo("Restarted the turns of active games", "count", n)
	}

	appCtx, appStop := context.WithCancel(context.Background())
	defer appStop()

	wsServer := ws.NewServer(appCtx, ws.Config{
		AllowedOrigins: cfg.AllowedOrigins,
		WriteWait:      cfg.WebSocketWriteWait,
		PongWait:       cfg.WebSocketPongWait,
		MaxMessageSize: cfg.WebSocketMaxMessageSize,
		TurnTimeout:    cfg.TurnTimeoutDuration,
		BotOfferDelay:  cfg.BotOfferDelay,
		MessagesPerSec: cfg.WSMaxMessagesPerSec,
		MessageBurst:   cfg.WSMessageBurst,
		MaxConnPerIP:   cfg.WSMaxConnPerIP,
		Compression:    cfg.WSCompression,
	}, jwt, store.NewPostgres(database, accounts))
	wsServer.StartWorkers()

	accounts.StartCleanup(appCtx)
	// Logins and logouts handled by other server processes
	go accounts.ListenSessions(appCtx, cfg.DatabaseURL)

	mailer, err := newMailer(cfg)
	if err != nil {
		util.LogError("Invalid mail configuration", err)
		os.Exit(1)
	}
	mailTasks := tasks.NewGroup(appCtx)

	// Create rate limiters
	authRateLimiter := util.NewRateLimiter(5, time.Minute)     // register / login
	refreshRateLimiter := util.NewRateLimiter(60, time.Minute) // refresh / logout; every page load refreshes the session

	mux := http.NewServeMux()

	// OpenAPI/Swagger UI (generated spec: swagger/swagger.json)
	if cfg.SwaggerUI {
		mux.Handle("/swagger/", httpSwagger.WrapHandler)
	}

	// Health checks
	ready := readyHandler(database.Conn().PingContext)
	mux.HandleFunc("/live", liveHandler)
	mux.HandleFunc("/ready", ready)
	mux.HandleFunc("/health", ready)

	// Public auth endpoints with rate limiting
	authHandlers := auth.NewHandlers(accounts, jwt, auth.CookieOptions{Secure: cfg.HTTPSOnly, SameSite: cfg.CookieSameSite})
	authHandler := util.RateLimitMiddleware(authRateLimiter)(http.HandlerFunc(authHandlers.Register))
	mux.Handle("/api/register", authHandler)

	loginHandler := util.RateLimitMiddleware(authRateLimiter)(http.HandlerFunc(authHandlers.Login))
	mux.Handle("/api/login", loginHandler)

	// Of its own: people behind one address may all begin as guests
	guestRateLimiter := util.NewRateLimiter(10, time.Minute)
	mux.Handle("/api/guest", util.RateLimitMiddleware(guestRateLimiter)(http.HandlerFunc(authHandlers.Guest)))
	mux.Handle("/api/guest/register", util.RateLimitMiddleware(authRateLimiter)(authHandlers.RegisterGuest(wsServer.Authenticate)))

	refreshHandler := util.RateLimitMiddleware(refreshRateLimiter)(http.HandlerFunc(authHandlers.Refresh))
	mux.Handle("/api/refresh", refreshHandler)

	if mailer != nil {
		authHandlers.EnablePasswordReset(mailer, cfg.PublicURL, mailTasks)
	}
	resetRateLimiter := util.NewRateLimiter(5, time.Minute)
	mux.Handle("/api/forgot-password", util.RateLimitMiddleware(resetRateLimiter)(http.HandlerFunc(authHandlers.ForgotPassword)))
	mux.Handle("/api/reset-password", util.RateLimitMiddleware(resetRateLimiter)(http.HandlerFunc(authHandlers.ResetPassword)))

	mux.Handle("/api/logout", util.RateLimitMiddleware(refreshRateLimiter)(http.HandlerFunc(authHandlers.Logout)))

	// One-time tickets for opening a WebSocket from a browser
	ticketRateLimiter := util.NewRateLimiter(60, time.Minute)
	mux.Handle("/api/ws-ticket", util.RateLimitMiddleware(ticketRateLimiter)(http.HandlerFunc(wsServer.IssueTicket)))

	// Finished games of the player
	historyRateLimiter := util.NewRateLimiter(60, time.Minute)
	mux.Handle("/api/games", util.RateLimitMiddleware(historyRateLimiter)(history.Handler(database, games.All(), wsServer.AuthenticateRegistered)))

	leaderboardRateLimiter := util.NewRateLimiter(60, time.Minute)
	mux.Handle("/api/leaderboard", util.RateLimitMiddleware(leaderboardRateLimiter)(leaderboard.Handler(database, games.All(), wsServer.Authenticate)))

	if cfg.ClientErrorReports {
		clientErrorLimiter := util.NewRateLimiter(10, time.Minute)
		mux.Handle("/api/client-errors", util.RateLimitMiddleware(clientErrorLimiter)(http.HandlerFunc(clienterrors.Handle)))
	}

	// WebSocket (will check auth in handler). As many as tickets, for clients that connect without them
	connectRateLimiter := util.NewRateLimiter(60, time.Minute)
	mux.Handle("/ws", util.RateLimitMiddleware(connectRateLimiter)(wsServer))

	mux.Handle("/", staticHandler("./web/dist", cfg.PublicURL))

	// Apply middleware chain: SecurityHeaders -> RequestID -> MaxBodySize -> CORS
	handler := util.SecurityHeadersMiddleware(cfg.HTTPSOnly)(
		util.RequestIDMiddleware(
			util.MaxBodySizeMiddleware(cfg.MaxRequestBodySize)(
				util.CORSMiddleware(cfg.AllowedOrigins)(telemetry.Middleware(mux)),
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

	telemetry.RegisterGauges(wsServer.ConnectionCount, database.CountActiveGames, func(ctx context.Context) (int, error) {
		return database.CountOverdueGames(ctx, time.Now().Add(-cfg.TurnTimeoutDuration-overdueGrace))
	})
	metricsServer := startMetricsServer(cfg.MetricsAddr)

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
		if err := wsServer.Shutdown(ctx); err != nil {
			util.LogError("WebSocket shutdown error", err)
		}
		select {
		case <-mailTasks.Close():
		case <-ctx.Done():
			util.LogWarn("Some letters were not sent before the shutdown")
		}
		if err := telemetryShutdown(ctx); err != nil {
			util.LogError("Telemetry shutdown error", err)
		}
		if metricsServer != nil {
			_ = metricsServer.Close()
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

// overdueGrace is how long after the end of a turn its game counts as stuck: expired turns are ended every second.
const overdueGrace = 30 * time.Second

// newMailer returns nil if the server cannot send letters. Outside production they go to the log.
func newMailer(cfg *util.Config) (mail.Sender, error) {
	if cfg.SMTPAddr != "" {
		site, err := url.Parse(cfg.PublicURL)
		if err != nil {
			return nil, err
		}
		return mail.NewSMTP(cfg.SMTPAddr, cfg.SMTPUsername, cfg.SMTPPassword, cfg.MailFrom, site.Hostname())
	}
	if cfg.TestEnvironment {
		return mail.Log{}, nil
	}
	util.LogWarn("SMTP_ADDR is not set: players cannot reset a forgotten password")
	return nil, nil
}

// startMetricsServer serves /metrics on its own address, so that it is not public together with the game.
// An empty address disables it.
func startMetricsServer(addr string) *http.Server {
	if addr == "" {
		return nil
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", telemetry.MetricsHandler())
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			util.LogError("Metrics server failed to start", err, "addr", addr)
			os.Exit(1)
		}
	}()
	util.LogInfo("Metrics enabled", "addr", addr)
	return srv
}

// staticHandler serves the built web client. Without a build it explains what to do: the sources in web/
// do not work in a browser and must not be published together with node_modules.
func staticHandler(dir, publicURL string) http.Handler {
	page := filepath.Join(dir, "index.html")
	if st, err := os.Stat(page); err == nil && !st.IsDir() {
		files := http.FileServer(http.Dir(dir))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// FileServer would list the files of a directory
			if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
				http.NotFound(w, r)
				return
			}
			// The names of the assets change together with their contents. The page must always be fresh:
			// an old one refers to assets that are gone after an update. (404 removes the header.)
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-store")
			}
			if r.URL.Path == "/" {
				servePage(w, r, page, publicURL)
				return
			}
			files.ServeHTTP(w, r)
		})
	}
	util.LogWarn("The web client is not built: run `make web-build` and restart the server", "dir", dir)
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "The web client is not built. Run `make web-build` and restart the server.", http.StatusServiceUnavailable)
	})
}

// servePage sends the page of the client. Messengers do not understand a relative address of the picture for links,
// and only the server knows the public one. The file is read every time: it may have been built again.
func servePage(w http.ResponseWriter, r *http.Request, page, publicURL string) {
	content, err := os.ReadFile(page) //nolint:gosec // the path does not depend on the request
	if err != nil {
		http.Error(w, "The web client is not available", http.StatusServiceUnavailable)
		return
	}
	content = bytes.Replace(content, []byte(`content="./share.jpg"`), []byte(`content="`+html.EscapeString(publicURL)+`/share.jpg"`), 1)
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(content))
}
