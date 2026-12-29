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

func (gs *GameState) isAway(playerID string) bool {
	gs.Lock()
	defer gs.Unlock()
	return gs.away[playerID]
}

// setAway returns false if nothing has changed.
func (gs *GameState) setAway(playerID string, away bool) bool {
	gs.Lock()
	defer gs.Unlock()
	if gs.away[playerID] == away {
		return false
	}
	if gs.away == nil {
		gs.away = make(map[string]bool)
	}
	gs.away[playerID] = away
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

// sendToOthers sends the state to everybody but one player. The caller must hold the game lock.
func (s *Service) sendToOthers(ctx context.Context, playerID string, g *game) {
	for _, id := range g.PlayerIDs {
		if id != playerID {
			s.sendState(ctx, id, g)
		}
	}
	s.sendToWatchers(ctx, g)
}
