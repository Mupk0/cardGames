package play

import (
	"context"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
)

// awayDelay is how long a player may be without a connection before the others are told. Reloading the page and
// renewing the access token take less.
const awayDelay = 3 * time.Second

// A turn that begins when its player has been away for awayGrace lasts only awayTurnTimeout: the opponent should not
// wait long for somebody who has left, but a lost network has time to come back.
const (
	awayGrace       = 20 * time.Second
	awayTurnTimeout = 10 * time.Second
)

func (gs *GameState) isAway(playerID string) bool {
	gs.Lock()
	defer gs.Unlock()
	return !gs.away[playerID].IsZero()
}

// awaySince returns the zero time if the player is not away.
func (gs *GameState) awaySince(playerID string) time.Time {
	gs.Lock()
	defer gs.Unlock()
	return gs.away[playerID]
}

// setAway returns false if nothing has changed.
func (gs *GameState) setAway(playerID string, away bool) bool {
	gs.Lock()
	defer gs.Unlock()
	if _, was := gs.away[playerID]; was == away {
		return false
	}
	if !away {
		delete(gs.away, playerID)
		return true
	}
	if gs.away == nil {
		gs.away = make(map[string]time.Time)
	}
	gs.away[playerID] = time.Now()
	return true
}

// ConnectionLost tells the others in the player's game about it, unless the player comes back soon. The game goes on.
func (s *Service) ConnectionLost(playerID string) {
	if playerID == db.BotID {
		return
	}
	s.tasks.Go(func() {
		select {
		case <-s.tasks.Context().Done():
			return
		case <-time.After(s.awayDelay):
		}
		if s.conns.IsConnected(playerID) {
			return
		}
		ctx := context.Background()
		gameState, gameID, unlock := s.lockPlayerGame(ctx, playerID)
		if gameState == nil {
			return
		}
		defer unlock()
		// Under the lock: whoever connects now waits for it in Resume, and then the others are told again
		if gameState.Finished || s.conns.IsConnected(playerID) || !s.inMemory(gameID).setAway(playerID, true) {
			return
		}
		util.LogInfoContext(ctx, "Player is away", "player_id", playerID, "game_id", gameID)
		s.sendToOthers(ctx, playerID, gameState)
	})
}

// playerBack ends what ConnectionLost has begun, and looks for the others, who may have been away since before a restart
// of the server. The caller must hold the game lock.
func (s *Service) playerBack(ctx context.Context, playerID string, g *game) {
	if s.inMemory(g.ID).setAway(playerID, false) {
		s.sendToOthers(ctx, playerID, g)
	}
	for _, id := range g.PlayerIDs {
		if id != playerID && !s.conns.IsConnected(id) {
			s.ConnectionLost(id)
		}
	}
}

// turnLimit is how long the current turn may take. It does not change during the turn, unless the player comes back.
func (s *Service) turnLimit(g *game) time.Duration {
	since := s.inMemory(g.ID).awaySince(g.CurrentPlayerID)
	if since.IsZero() || g.TurnStartTime.Before(since.Add(s.awayGrace)) {
		return s.turnTimeout
	}
	return min(s.turnTimeout, s.awayTurnTimeout)
}

// gamesWithAway returns the games in which somebody is away.
func (s *Service) gamesWithAway() map[string]bool {
	found := make(map[string]bool)
	for id, gs := range s.snapshotGameStates() {
		gs.Lock()
		if len(gs.away) > 0 {
			found[id] = true
		}
		gs.Unlock()
	}
	return found
}

// sendToOthers sends the state to everybody but one player. The caller must hold the game lock.
func (s *Service) sendToOthers(ctx context.Context, playerID string, g *game) {
	for _, id := range g.PlayerIDs {
		if id != playerID {
			s.sendState(ctx, id, g)
		}
	}
	s.sendToWatchers(ctx, g)
}
