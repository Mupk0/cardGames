// Package ws is the WebSocket endpoint: it authenticates connections, passes client messages to the game
// (package play) and the lobby (package lobby), and handles disconnects and shutdown.
package ws

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Mupk0/cardGames/internal/auth"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/hub"
	"github.com/Mupk0/cardGames/internal/lobby"
	"github.com/Mupk0/cardGames/internal/play"
	"github.com/Mupk0/cardGames/internal/tasks"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
	"github.com/gorilla/websocket"
)

// Accounts checks sessions and returns user profiles.
type Accounts interface {
	// ValidateAccessSession returns auth.ErrSessionEnded if the session has been replaced by a newer login. Other
	// errors do not mean that.
	ValidateAccessSession(ctx context.Context, userID string, sessionID int64) error
	User(ctx context.Context, userID string) (*auth.User, error)
}

// Repository is everything the server stores; store.Postgres implements it.
type Repository interface {
	Accounts
	play.GameRepository
	play.Players
	lobby.LobbyRepository
}

// Config holds the server settings.
type Config struct {
	AllowedOrigins []string // for browsers; the server's own host is always allowed
	WriteWait      time.Duration
	PongWait       time.Duration // a connection without pongs is closed after this time
	MaxMessageSize int64         // of an incoming message, in bytes
	TurnTimeout    time.Duration
	BotOfferDelay  time.Duration // a search without an opponent before the bot is offered, 0 = never
	MessagesPerSec float64       // average rate of incoming messages per connection, 0 = no limit
	MessageBurst   int           // 0 = derived from MessagesPerSec
	MaxConnPerIP   int           // 0 = no limit
	Compression    bool          // compress large messages if the client supports it
}

// pingPeriod must be less than PongWait.
func (c Config) pingPeriod() time.Duration { return c.PongWait * 9 / 10 }

func (c Config) messageBurst() int {
	if c.MessageBurst > 0 {
		return c.MessageBurst
	}
	return int(c.MessagesPerSec) + 10
}

// Server serves WebSocket connections.
type Server struct {
	cfg      Config
	jwt      *auth.JWTService
	accounts Accounts
	hub      *hub.Hub
	games    *play.Service
	lobby    *lobby.Service
	tasks    *tasks.Group
	tickets  *ticketStore
	upgrader websocket.Upgrader
}

// NewServer connects the game, the lobby and the connections. ctx stops background workers: cancel it
// before calling Shutdown.
func NewServer(ctx context.Context, cfg Config, jwt *auth.JWTService, repo Repository) *Server {
	s := &Server{
		cfg:      cfg,
		jwt:      jwt,
		accounts: repo,
		hub:      hub.New(cfg.WriteWait, cfg.MaxConnPerIP),
		tasks:    tasks.NewGroup(ctx),
		tickets:  newTicketStore(),
		upgrader: newUpgrader(cfg.AllowedOrigins, cfg.Compression),
	}
	engines := games.All()
	telemetry.RegisterKinds(maps.Keys(engines))
	s.games = play.New(play.Config{
		Repo: repo, Engines: engines, Players: repo, Connections: s.hub, Tasks: s.tasks, TurnTimeout: cfg.TurnTimeout,
		// The players are back in the lobby and see its numbers again
		OnFinished: func(ctx context.Context, playerID string) { s.lobby.Join(ctx, playerID) },
	})
	s.lobby = lobby.New(lobby.Config{
		Repo: repo, Engines: engines, Connections: s.hub, Games: s.games, Tasks: s.tasks, BotOfferDelay: cfg.BotOfferDelay,
	})
	return s
}

// StartWorkers starts turn timeouts, periodic matchmaking and memory cleanup.
func (s *Server) StartWorkers() {
	s.games.StartTurnTimeoutChecker()
	s.lobby.StartMatchmaker()
	s.games.StartCleanup()
}

func newUpgrader(allowedOrigins []string, compression bool) websocket.Upgrader {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[origin] = true
	}
	return websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			if origin == "" {
				// Allow connections without Origin header (e.g., same-origin, mobile apps)
				return true
			}
			if allowed[origin] {
				return true
			}
			// Same-host fallback: static UI and /ws are served by the same server (e.g. LAN IP).
			if u, err := url.Parse(origin); err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host) {
				return true
			}
			util.LogWarn("WebSocket origin rejected", "origin", origin, "host", r.Host)
			return false
		},
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		// The hub decides which messages are worth it
		EnableCompression: compression,
	}
}

// ConnectionCount returns the number of open connections.
func (s *Server) ConnectionCount() int { return s.hub.Count() }

// Shutdown rejects new connections, closes the open ones and waits until the actions in progress are
// saved. Cancel the context given to NewServer first: background workers are waited for as well.
// http.Server.Shutdown does none of this, because it does not track WebSocket connections.
func (s *Server) Shutdown(ctx context.Context) error {
	done := s.tasks.Close()

	n := s.hub.CloseAll(websocket.CloseServiceRestart, "Server is restarting")
	util.LogInfoContext(ctx, "WebSocket connections closed", "count", n)

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
