package play

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// maxListedGames is how many games of every kind are offered to watch at once.
const maxListedGames = 10

// listedGamesAge is how old the list of games to watch may be. It is the same for everybody, so however often players
// ask for it, the database is asked once in this time.
const listedGamesAge = time.Second

// listedGames is the last answer of the database, also if it was an error.
type listedGames struct {
	sync.Mutex
	at    time.Time
	games db.RatedGames // not to be changed
	err   error
}

func (s *Service) ratedGames(ctx context.Context) (db.RatedGames, error) {
	s.listed.Lock()
	defer s.listed.Unlock()
	if time.Since(s.listed.at) >= listedGamesAge {
		// The answer is for others too, so it must not depend on the connection of this player
		s.listed.games, s.listed.err = s.repo.ListRatedGames(context.WithoutCancel(ctx), maxListedGames)
		s.listed.at = time.Now()
	}
	return s.listed.games, s.listed.err
}

// ListGames sends the games that can be watched. Games with a friend are private and not among them.
func (s *Service) ListGames(ctx context.Context, playerID string) {
	active, err := s.ratedGames(ctx)
	if err != nil {
		util.LogErrorContext(ctx, "Error listing games to watch", err, "player_id", playerID)
		s.conns.SendError(ctx, playerID, err)
		return
	}
	list := make([]message.ListedGame, 0, len(active.Games))
	for _, g := range active.Games {
		listed := message.ListedGame{GameID: g.ID, Kind: g.Kind, DeckSize: g.DeckSize, ElapsedTime: max(0, int(time.Since(g.StartTime).Seconds()))}
		for _, p := range g.Players {
			listed.Players = append(listed.Players, message.ListedPlayer(p))
		}
		list = append(list, listed)
	}
	s.conns.Send(ctx, playerID, message.Games{Type: message.TypeGames, Games: list, CountByKind: active.ByKind})
}

// Watch sends the state of a game to a player who does not take part in it, now and after every move. It
// replaces the game watched before.
func (s *Service) Watch(ctx context.Context, playerID, gameID string) {
	activeID, err := s.ActiveGame(ctx, playerID)
	if err != nil {
		util.LogErrorContext(ctx, "Error checking for an active game", err, "player_id", playerID)
		s.conns.SendError(ctx, playerID, err)
		return
	}
	if activeID != "" {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.AlreadyInGame, "You cannot watch a game while playing"))
		return
	}

	unlock := s.lockGame(gameID)
	defer unlock()
	gameState, err := s.loadGame(ctx, gameID)
	if err != nil || gameState.Unrated {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameNotFound, "Game not found"))
		return
	}
	if gameState.Finished {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameFinished, "Game is finished"))
		return
	}
	s.watchers.add(playerID, gameID)
	util.LogInfoContext(ctx, "Player watches a game", "player_id", playerID, "game_id", gameID)
	s.conns.Send(ctx, playerID, gameState.position.View("", s.table(ctx, gameState)))
}

// StopWatching does nothing if the player does not watch a game.
func (s *Service) StopWatching(playerID string) { s.watchers.remove(playerID) }

// sendToWatchers sends the state after a move. After the last one nobody watches the game any more. The
// caller must hold the game lock.
func (s *Service) sendToWatchers(ctx context.Context, gameState *game, table games.Table) {
	watchers := s.watchers.of(gameState.ID)
	if len(watchers) == 0 {
		return
	}
	if gameState.Finished {
		s.watchers.removeGame(gameState.ID)
	}
	msg := gameState.position.View("", table)
	for _, playerID := range watchers {
		s.conns.Send(ctx, playerID, msg)
	}
}

// watchers knows who watches which game, one at most. It is asked after every move, so it keeps the players of every
// game together. The zero value is empty.
type watchers struct {
	mu     sync.Mutex
	gameOf map[string]string              // by player ID
	byGame map[string]map[string]struct{} // the players by game ID; no empty sets
}

// add replaces the game that the player has watched before.
func (w *watchers) add(playerID, gameID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.removeLocked(playerID)
	if w.gameOf == nil {
		w.gameOf, w.byGame = make(map[string]string), make(map[string]map[string]struct{})
	}
	if w.byGame[gameID] == nil {
		w.byGame[gameID] = make(map[string]struct{})
	}
	w.gameOf[playerID] = gameID
	w.byGame[gameID][playerID] = struct{}{}
}

func (w *watchers) remove(playerID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.removeLocked(playerID)
}

func (w *watchers) removeLocked(playerID string) {
	gameID, watching := w.gameOf[playerID]
	if !watching {
		return
	}
	delete(w.gameOf, playerID)
	delete(w.byGame[gameID], playerID)
	if len(w.byGame[gameID]) == 0 {
		delete(w.byGame, gameID)
	}
}

func (w *watchers) removeGame(gameID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for playerID := range w.byGame[gameID] {
		delete(w.gameOf, playerID)
	}
	delete(w.byGame, gameID)
}

func (w *watchers) of(gameID string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Collect(maps.Keys(w.byGame[gameID]))
}

func (w *watchers) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.gameOf)
}
