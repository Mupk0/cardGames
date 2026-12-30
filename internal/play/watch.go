package play

import (
	"context"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// maxListedGames is how many games are offered to watch at once.
const maxListedGames = 10

// listedGamesAge is how old the list of games to watch may be. It is the same for everybody, so however often players
// ask for it, the database is asked once in this time.
const listedGamesAge = time.Second

// listedGames is the last answer of the database, also if it was an error.
type listedGames struct {
	sync.Mutex
	at    time.Time
	games []db.ActiveGame // not to be changed
	err   error
}

func (s *Service) ratedGames(ctx context.Context) ([]db.ActiveGame, error) {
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
	games := make([]message.ListedGame, 0, len(active))
	for _, g := range active {
		listed := message.ListedGame{GameID: g.ID, Kind: g.Kind, DeckSize: g.DeckSize, ElapsedTime: max(0, int(time.Since(g.StartTime).Seconds()))}
		for _, p := range g.Players {
			listed.Players = append(listed.Players, message.ListedPlayer(p))
		}
		games = append(games, listed)
	}
	s.conns.Send(ctx, playerID, message.Games{Type: message.TypeGames, Games: games})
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
	s.watchers.Lock()
	s.watchers.gameOf[playerID] = gameID
	s.watchers.Unlock()
	util.LogInfoContext(ctx, "Player watches a game", "player_id", playerID, "game_id", gameID)
	s.conns.Send(ctx, playerID, gameState.position.View("", s.table(ctx, gameState)))
}

// StopWatching does nothing if the player does not watch a game.
func (s *Service) StopWatching(playerID string) {
	s.watchers.Lock()
	defer s.watchers.Unlock()
	delete(s.watchers.gameOf, playerID)
}

// sendToWatchers sends the state after a move. After the last one nobody watches the game any more. The
// caller must hold the game lock.
func (s *Service) sendToWatchers(ctx context.Context, gameState *game) {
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
	msg := gameState.position.View("", s.table(ctx, gameState))
	for _, playerID := range watchers {
		s.conns.Send(ctx, playerID, msg)
	}
}
