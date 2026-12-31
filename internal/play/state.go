package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

// GameState is what is known about a game besides its stored position. The position itself is loaded
// from the repository before every action.
type GameState struct {
	sync.Mutex
	// missedTurns counts consecutive timeouts per player. It is not persisted: after a server restart
	// players get a fresh chance to return.
	missedTurns map[string]int
	// botThinks is true while a move of the bot is scheduled
	botThinks bool
	// away has the players whose lost connection the others have been told about, and since when
	away map[string]time.Time
	// players have this game in states.gameOf. Guarded by the lock of states
	players []string
}

func (gs *GameState) missedTurnCount(playerID string) int {
	gs.Lock()
	defer gs.Unlock()
	return gs.missedTurns[playerID]
}

func (gs *GameState) recordMissedTurn(playerID string) {
	gs.Lock()
	defer gs.Unlock()
	if gs.missedTurns == nil {
		gs.missedTurns = make(map[string]int)
	}
	gs.missedTurns[playerID]++
}

// recordPlayedTurn is called for real moves only. Selecting an attack card without ending the turn
// does not count, otherwise a player could stall the game forever.
func (gs *GameState) recordPlayedTurn(playerID string) {
	gs.Lock()
	defer gs.Unlock()
	delete(gs.missedTurns, playerID)
}

// inMemory returns the in-memory state of an unfinished game, creating it if necessary.
func (s *Service) inMemory(gameID string) *GameState {
	s.states.Lock()
	defer s.states.Unlock()
	return s.inMemoryLocked(gameID)
}

func (s *Service) inMemoryLocked(gameID string) *GameState {
	gs := s.states.byID[gameID]
	if gs == nil {
		gs = &GameState{}
		s.states.byID[gameID] = gs
	}
	return gs
}

// rememberGame lets the next move of the player find the game without a search, and the periodic cleanup find it too.
func (s *Service) rememberGame(playerID, gameID string) {
	s.states.Lock()
	defer s.states.Unlock()
	gs := s.inMemoryLocked(gameID)
	if !slices.Contains(gs.players, playerID) {
		gs.players = append(gs.players, playerID)
	}
	s.states.gameOf[playerID] = gameID
}

// clearGameState removes the in-memory state of a finished game.
func (s *Service) clearGameState(gameID string) {
	s.states.Lock()
	defer s.states.Unlock()
	s.forgetGame(gameID)
}

// forgetGame must be called with s.states locked.
func (s *Service) forgetGame(gameID string) {
	gs := s.states.byID[gameID]
	if gs == nil {
		return
	}
	for _, playerID := range gs.players {
		if s.states.gameOf[playerID] == gameID { // otherwise they play another one already
			delete(s.states.gameOf, playerID)
		}
	}
	delete(s.states.byID, gameID)
}

// game is a stored game together with its position. The rules of its kind change only the position: storePosition
// copies the change into the stored part.
type game struct {
	*db.GameModel
	position games.Position
}

// loadGame returns a game that the caller may change.
func (s *Service) loadGame(ctx context.Context, gameID string) (*game, error) {
	stored, err := s.repo.LoadGame(ctx, gameID)
	if err != nil {
		return nil, err
	}
	g := &game{GameModel: stored}
	if g.position, err = s.engines.Decode(stored.Kind, stored.Position); err != nil {
		return nil, fmt.Errorf("load game %s: %w", gameID, err)
	}
	return g, nil
}

func (g *game) storePosition() error {
	data, err := json.Marshal(g.position)
	if err != nil {
		return fmt.Errorf("encode the position of game %s: %w", g.ID, err)
	}
	g.Position, g.CurrentPlayerID = data, g.position.CurrentPlayer()
	return nil
}

func (g *game) has(playerID string) bool { return slices.Contains(g.PlayerIDs, playerID) }

// lockPlayerGame finds the player's active game, locks it (see lockGame) and loads it. If there is no
// active game, it returns nil and there is nothing to unlock. The game may have finished while the lock
// was awaited, so check Finished.
func (s *Service) lockPlayerGame(ctx context.Context, playerID string) (gameState *game, gameID string, unlock func()) {
	s.states.Lock()
	known := s.states.gameOf[playerID]
	s.states.Unlock()
	if known != "" {
		if gameState, unlock = s.lockAndLoad(ctx, playerID, known); gameState != nil && !gameState.Finished {
			return gameState, known, unlock
		}
	}

	gameID, err := s.ActiveGame(ctx, playerID)
	if err != nil || gameID == "" {
		return gameState, known, unlock // the known game if it has finished
	}
	if gameState != nil {
		unlock()
	}
	gameState, unlock = s.lockAndLoad(ctx, playerID, gameID)
	return gameState, gameID, unlock
}

// lockAndLoad locks and loads a game of the player and remembers it until it is finished. If loading
// fails, it returns nil and the game is not locked.
func (s *Service) lockAndLoad(ctx context.Context, playerID, gameID string) (*game, func()) {
	unlock := s.lockGame(gameID)
	loaded := false
	defer func() {
		if !loaded { // also after a panic: the game would stay locked forever
			unlock()
		}
	}()
	gameState, err := s.loadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading the player's game", err, "player_id", playerID, "game_id", gameID)
		return nil, nil
	}
	loaded = true
	if gameState.Finished {
		s.clearGameState(gameID)
		return gameState, unlock
	}
	s.rememberGame(playerID, gameID)
	return gameState, unlock
}

// finishGame marks the game as finished and saves it together with player statistics in a single
// transaction, then drops the in-memory state. An empty loserID means a draw: statistics are unchanged.
//
// The event is what has ended the game: a move, giving up or missed turns.
//
// When several handlers finish the same game at once, only the first one succeeds; the others get
// db.ErrGameFinished and must not broadcast a result.
func (s *Service) finishGame(ctx context.Context, g *game, loserID, reason string, event db.GameEvent) error {
	g.Finished = true
	g.FinishReason = reason
	g.WinnerID = loserID // the column is called so, but holds the loser
	g.CurrentPlayerID = ""

	var absent []string
	for _, id := range g.PlayerIDs {
		if id != db.BotID && !s.conns.IsConnected(id) { // whoever connects now waits for the lock in Resume
			absent = append(absent, id)
		}
	}
	err := s.repo.FinishGame(ctx, g.GameModel, event, loserID, absent)
	countSaveError(telemetry.SaveFinish, err)
	if err == nil {
		telemetry.GamesFinished.WithLabelValues(g.Kind).Inc()
		util.LogInfoContext(ctx, "Game finished", "game_id", g.ID, "loser_id", loserID, "reason", reason)
		for _, id := range g.PlayerIDs {
			if s.onFinished != nil && s.conns.IsConnected(id) {
				s.onFinished(ctx, id)
			}
		}
	}
	if err == nil || errors.Is(err, db.ErrGameFinished) {
		s.clearGameState(g.ID)
	}
	return err
}
