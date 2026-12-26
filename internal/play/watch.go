package play

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
)

// maxListedGames is how many games are offered to watch at once.
const maxListedGames = 20

// listedGame is a game that can be watched.
type listedGame struct {
	GameID      string         `json:"game_id"`
	Players     []listedPlayer `json:"players"`
	DeckSize    int            `json:"deck_size"`
	ElapsedTime int            `json:"elapsed_time"` // seconds
}

type listedPlayer struct {
	Username string `json:"username"`
	Rating   int    `json:"rating"`
}

// ListGames sends the games that can be watched. Games with a friend are private and not among them.
func (s *Service) ListGames(ctx context.Context, playerID string) {
	active, err := s.repo.ListRatedGames(ctx, maxListedGames)
	if err != nil {
		util.LogErrorContext(ctx, "Error listing games to watch", err, "player_id", playerID)
		s.conns.SendError(ctx, playerID, err)
		return
	}
	games := make([]listedGame, 0, len(active))
	for _, g := range active {
		listed := listedGame{GameID: g.ID, DeckSize: g.DeckSize, ElapsedTime: max(0, int(time.Since(g.StartTime).Seconds()))}
		for _, p := range g.Players {
			listed.Players = append(listed.Players, listedPlayer(p))
		}
		games = append(games, listed)
	}
	s.conns.Send(ctx, playerID, map[string]any{"type": "games", "games": games})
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
	gameState, err := s.repo.LoadGame(ctx, gameID)
	if err != nil || gameState.Unrated {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameNotFound, "Game not found"))
		return
	}
	if gameState.Finished {
		s.conns.SendError(ctx, playerID, apperr.New(apperr.GameFinished, "Game is finished"))
		return
	}
	s.watchers.Lock()
	s.watchers.gameOf[playerID] = gameID
	s.watchers.Unlock()
	util.LogInfoContext(ctx, "Player watches a game", "player_id", playerID, "game_id", gameID)
	s.conns.Send(ctx, playerID, s.watchMessage(ctx, gameState))
}

// StopWatching does nothing if the player does not watch a game.
func (s *Service) StopWatching(playerID string) {
	s.watchers.Lock()
	defer s.watchers.Unlock()
	delete(s.watchers.gameOf, playerID)
}

// sendToWatchers sends the state after a move. After the last one nobody watches the game any more. The
// caller must hold the game lock.
func (s *Service) sendToWatchers(ctx context.Context, gameState *db.GameModel) {
	var watchers []string
	s.watchers.Lock()
	for playerID, gameID := range s.watchers.gameOf {
		if gameID != gameState.ID {
			continue
		}
		watchers = append(watchers, playerID)
		if gameState.Finished {
			delete(s.watchers.gameOf, playerID)
		}
	}
	s.watchers.Unlock()
	if len(watchers) == 0 {
		return
	}
	msg := s.watchMessage(ctx, gameState)
	for _, playerID := range watchers {
		s.conns.Send(ctx, playerID, msg)
	}
}

// watchMessage is the state without anything that only one of the players knows: a watcher could tell it to
// the opponent.
func (s *Service) watchMessage(ctx context.Context, gameState *db.GameModel) *GameStateMessage {
	msg := s.stateMessage(ctx, gameState, "", []string{})
	msg.Type = "watch_state"
	// The stored order may change, and the players must keep their places on the screen
	slices.SortFunc(msg.Players, func(a, b PlayerInfo) int { return cmp.Compare(a.ID, b.ID) })
	return msg
}
