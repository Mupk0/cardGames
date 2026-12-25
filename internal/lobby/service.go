package lobby

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/tasks"
	"github.com/Mupk0/cardsGo/internal/util"
)

// LobbyRepository stores the players who wait for a game, and creates games for them.
type LobbyRepository interface {
	// LobbyUpsert adds a player or changes their status. The search time starts when ready becomes true.
	LobbyUpsert(ctx context.Context, playerID string, ready bool) error
	LobbyList(ctx context.Context) ([]db.LobbyEntry, error)
	LobbyRemove(ctx context.Context, playerID string) error
	UpdatePlayerConnected(ctx context.Context, playerID string, connected bool) error
	// GetActiveGameForPlayer returns "" if the player has no unfinished game.
	GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error)
	// CreateGame saves a new game.
	CreateGame(ctx context.Context, game *db.GameModel) error
}

// Users provides names and statistics of players.
type Users interface {
	UserOfPlayer(ctx context.Context, playerID string) (*auth.User, error)
}

// Connections delivers messages to players.
type Connections interface {
	SendError(ctx context.Context, playerID string, err error)
	Broadcast(ctx context.Context, msg any)
}

// Games notifies players about the games started for them.
type Games interface {
	AnnounceNewGame(ctx context.Context, gameID string)
}

// Config lists what a Service needs.
type Config struct {
	Repo        LobbyRepository
	Users       Users
	Connections Connections
	Games       Games
	Tasks       *tasks.Group
}

// Service manages waiting players and starts games for them.
type Service struct {
	repo  LobbyRepository
	users Users
	conns Connections
	games Games
	tasks *tasks.Group

	startGameMutex sync.Mutex // prevents concurrent game starts
	matchmakerOnce sync.Once

	updateScheduled atomic.Bool // a lobby_update is going to be sent
	updateMutex     sync.Mutex  // keeps the updates in order: an older list must not arrive last
}

// New creates a service. The periodic matchmaking is started separately.
func New(cfg Config) *Service {
	return &Service{repo: cfg.Repo, users: cfg.Users, conns: cfg.Connections, games: cfg.Games, tasks: cfg.Tasks}
}

// Join adds a connected player to the lobby. Players join not ready.
func (s *Service) Join(ctx context.Context, playerID string) {
	if err := s.repo.LobbyUpsert(ctx, playerID, false); err != nil {
		util.LogErrorContext(ctx, "Error upserting player to lobby", err, "player_id", playerID)
	} else {
		util.LogInfoContext(ctx, "Player joined lobby", "player_id", playerID)
	}
	s.Broadcast()
	s.startMatchesSoon()
}

// SetReady processes a player's ready status update: true starts the search for an opponent.
func (s *Service) SetReady(ctx context.Context, playerID string, ready bool) {
	if ready {
		activeID, err := s.repo.GetActiveGameForPlayer(ctx, playerID)
		if err != nil {
			util.LogErrorContext(ctx, "Error checking active game before set_ready", err, "player_id", playerID)
			s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Could not verify game state; try again"))
			return
		}
		if activeID != "" {
			s.conns.SendError(ctx, playerID, apperr.New(apperr.AlreadyInGame, "You already have an active game. Finish it or rejoin before searching for a new match."))
			return
		}
	}
	if err := s.repo.LobbyUpsert(ctx, playerID, ready); err != nil {
		util.LogErrorContext(ctx, "Error updating lobby status", err, "player_id", playerID, "ready", ready)
	}
	s.Broadcast()
	// Try to start game if enough players are ready
	s.startMatchesSoon()
}

// Leave removes a player who has left the lobby on their own.
func (s *Service) Leave(ctx context.Context, playerID string) {
	if err := s.repo.LobbyRemove(ctx, playerID); err != nil {
		util.LogErrorContext(ctx, "Error removing player from lobby", err, "player_id", playerID)
	} else {
		util.LogInfoContext(ctx, "Player left lobby", "player_id", playerID)
	}
	s.SetConnected(ctx, playerID, false)
	s.Broadcast()
}

// Drop removes a player whose connection is lost, so that they are not matched while disconnected.
func (s *Service) Drop(ctx context.Context, playerID string) {
	if err := s.repo.LobbyRemove(ctx, playerID); err != nil {
		util.LogErrorContext(ctx, "Error removing player from lobby on disconnect", err, "player_id", playerID)
		return
	}
	util.LogInfoContext(ctx, "Player removed from lobby immediately on disconnect", "player_id", playerID)
	s.Broadcast()
}

// SetConnected stores whether the player is connected.
func (s *Service) SetConnected(ctx context.Context, playerID string, connected bool) {
	if err := s.repo.UpdatePlayerConnected(ctx, playerID, connected); err != nil {
		util.LogErrorContext(ctx, "Error updating connected flag", err, "player_id", playerID, "connected", connected)
	}
}

// updateDelay joins changes of the lobby that follow each other into one lobby_update.
const updateDelay = 150 * time.Millisecond

// Broadcast sends the lobby state to all connected players soon. Changes made in the meantime are
// included, so calling it again before that costs nothing.
func (s *Service) Broadcast() {
	if s.updateScheduled.Swap(true) {
		return
	}
	ctx := s.tasks.Context()
	s.tasks.Go(func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateDelay):
		}
		// Before reading the list: a change made after that needs another update
		s.updateScheduled.Store(false)
		s.sendUpdate(ctx)
	})
}

func (s *Service) sendUpdate(ctx context.Context) {
	s.updateMutex.Lock()
	defer s.updateMutex.Unlock()
	players, err := s.playerList(ctx)
	if err != nil {
		util.LogWarnContext(ctx, "Error loading the lobby for lobby_update", "error", err)
		return // an empty list would look as if everybody had left
	}
	s.conns.Broadcast(ctx, map[string]any{"type": "lobby_update", "lobby_players": players})
}

// playerList returns the players in the lobby with their usernames and statistics.
func (s *Service) playerList(ctx context.Context) ([]map[string]any, error) {
	entries, err := s.repo.LobbyList(ctx)
	if err != nil {
		return nil, fmt.Errorf("get lobby players: %w", err)
	}
	var players []map[string]any
	for _, e := range entries {
		username, wins, losses, rating := e.PlayerID, 0, 0, e.Rating
		if user, err := s.users.UserOfPlayer(ctx, e.PlayerID); err == nil {
			username, wins, losses, rating = user.Username, user.Wins, user.Losses, user.Rating
		}
		players = append(players, map[string]any{
			"id":       e.PlayerID,
			"username": username,
			"ready":    e.Ready,
			"wins":     wins,
			"losses":   losses,
			"rating":   rating,
		})
	}
	return players, nil
}
