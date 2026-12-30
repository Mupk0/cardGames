// Package play runs games: moves, turn timeouts, surrender and sending the state to the players.
// It knows nothing about WebSocket, PostgreSQL and the rules: see Connections, GameRepository and games.Engine.
package play

import (
	"context"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/tasks"
	"github.com/Mupk0/cardGames/internal/util"
)

// GameRepository stores games. The stored game is the source of truth.
type GameRepository interface {
	// LoadGame returns a copy that the caller may change.
	LoadGame(ctx context.Context, gameID string) (*db.GameModel, error)
	// SaveGame updates a game and adds the event that has changed it to its log. Saving over a finished game returns db.ErrGameFinished.
	SaveGame(ctx context.Context, game *db.GameModel, event db.GameEvent) error
	// FinishGame is SaveGame for a finished game. Player statistics are updated together with it or not
	// at all; an empty loserID means a draw, which does not change them. The result waits for the absent
	// players, see TakeUnseenResult.
	FinishGame(ctx context.Context, game *db.GameModel, event db.GameEvent, loserID string, absent []string) error
	// TakeUnseenResult returns, only once, the last game of the player if it ended without them, or "".
	TakeUnseenResult(ctx context.Context, playerID string) (string, error)
	// GetActiveGameForPlayer returns "" if the player has no unfinished game.
	GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error)
	// ListTurns returns the current turns of unfinished games that started at or before startedBefore.
	ListTurns(ctx context.Context, startedBefore time.Time) ([]db.Turn, error)
	// FilterFinishedGames returns those of the given games that are finished.
	FilterFinishedGames(ctx context.Context, gameIDs []string) ([]string, error)
	// ListRatedGames returns unfinished rated games, those of the strongest players first.
	ListRatedGames(ctx context.Context, limit int) ([]db.ActiveGame, error)
}

// Players provides information about players.
type Players interface {
	Username(ctx context.Context, playerID string) string
	// Rating is the one in a kind of game, or 0 if the player is not found or a guest.
	Rating(ctx context.Context, playerID, kind string) int
}

// Connections delivers messages to players. Messages to players who are not connected are dropped.
type Connections interface {
	Send(ctx context.Context, playerID string, msg any)
	SendError(ctx context.Context, playerID string, err error)
	IsConnected(playerID string) bool
}

// Config lists what a Service needs.
type Config struct {
	Repo        GameRepository
	Engines     games.Engines
	Players     Players
	Connections Connections
	Tasks       *tasks.Group
	// TurnTimeout is the time for a turn. Some games have less, see games.Engine
	TurnTimeout time.Duration
	// OnFinished is called for every connected player of a finished game before they learn about its end, so
	// that it cannot undo what they do next. Optional.
	OnFinished func(ctx context.Context, playerID string)
}

// Service executes players' actions. All actions of one game run strictly one after another.
type Service struct {
	repo        GameRepository
	engines     games.Engines
	players     Players
	conns       Connections
	tasks       *tasks.Group
	turnTimeout time.Duration
	botDelay    time.Duration
	awayDelay   time.Duration
	awayGrace   time.Duration
	// awayTurnTimeout is the most that a turn takes for a player who has been away for awayGrace
	awayTurnTimeout time.Duration
	onFinished      func(ctx context.Context, playerID string)

	listed listedGames

	// states is the in-memory state of games by game ID
	states struct {
		sync.Mutex
		byID map[string]*GameState
		// gameOf holds the unfinished games of players by player ID, so that a move needs no search. A game
		// may have ended in another process, so check the loaded game before using it.
		gameOf map[string]string
	}
	// watchers holds the games that players watch by player ID
	watchers struct {
		sync.Mutex
		gameOf map[string]string
	}
	// locks holds one mutex per game that is being used right now
	locks struct {
		sync.Mutex
		byID map[string]*gameLock
	}
	// timeoutSlots limits how many expired games are handled at once, so that players' actions always have
	// free database connections (see DB_MAX_OPEN_CONNS).
	timeoutSlots chan struct{}

	timeoutCheckerOnce, cleanupOnce sync.Once
}

// New creates a service. Background workers are started separately.
func New(cfg Config) *Service {
	s := &Service{
		repo:            cfg.Repo,
		engines:         cfg.Engines,
		players:         cfg.Players,
		conns:           cfg.Connections,
		tasks:           cfg.Tasks,
		turnTimeout:     cfg.TurnTimeout,
		botDelay:        botDelay,
		awayDelay:       awayDelay,
		awayGrace:       awayGrace,
		awayTurnTimeout: awayTurnTimeout,
		onFinished:      cfg.OnFinished,
		timeoutSlots:    make(chan struct{}, 8),
	}
	s.states.byID = make(map[string]*GameState)
	s.states.gameOf = make(map[string]string)
	s.watchers.gameOf = make(map[string]string)
	s.locks.byID = make(map[string]*gameLock)
	return s
}

// ActiveGame returns the ID of the player's unfinished game or "".
func (s *Service) ActiveGame(ctx context.Context, playerID string) (string, error) {
	return s.repo.GetActiveGameForPlayer(ctx, playerID)
}

// Resume sends the state of the player's unfinished game to a player who has just connected. It returns
// false if there is no such game.
func (s *Service) Resume(ctx context.Context, playerID string) bool {
	gameState, gameID, unlock := s.lockPlayerGame(ctx, playerID)
	if gameState == nil {
		return false
	}
	defer unlock()
	if gameState.Finished { // since the search
		return false
	}
	util.LogInfoContext(ctx, "Player connected to active game", "player_id", playerID, "game_id", gameID)
	s.playerBack(ctx, playerID, gameState) // first: it may give the player more time
	s.sendState(ctx, playerID, gameState)
	s.scheduleBot(gameState) // it may have been its turn when the server stopped
	return true
}

// SendMissedResult tells a player who has just connected how their last game ended, if that happened without them.
func (s *Service) SendMissedResult(ctx context.Context, playerID string) {
	gameID, err := s.repo.TakeUnseenResult(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error finding a missed result", err, "player_id", playerID)
		return
	}
	if gameID == "" {
		return
	}
	unlock := s.lockGame(gameID)
	defer unlock()
	gameState, err := s.loadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading a missed result", err, "player_id", playerID, "game_id", gameID)
		return
	}
	table := s.table(ctx, gameState)
	table.EndedWhileAway = true
	s.conns.Send(ctx, playerID, gameState.position.View(playerID, table))
}

// AnnounceNewGame tells the players that their game has started and sends them its state.
func (s *Service) AnnounceNewGame(ctx context.Context, gameID string) {
	util.LogInfoContext(ctx, "Game started, notifying players", "game_id", gameID)
	gameState, err := s.repo.LoadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error reloading game", err, "game_id", gameID)
		return
	}
	if gameState.Finished {
		return
	}
	for _, playerID := range gameState.PlayerIDs {
		if ctx.Err() != nil {
			return
		}
		s.StopWatching(playerID)
		if !s.conns.IsConnected(playerID) {
			util.LogDebugContext(ctx, "Player not connected, skipping notification", "player_id", playerID, "game_id", gameID)
			s.ConnectionLost(playerID) // before there was a game to tell about
			continue
		}
		util.LogDebugContext(ctx, "Notifying player about new game", "player_id", playerID, "game_id", gameID)
		s.conns.Send(ctx, playerID, message.NewGame{Type: message.TypeNewGame, GameID: gameID})
		// Small delay between messages to avoid overwhelming the connection
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
		s.SendState(ctx, playerID, gameID)
	}
}
