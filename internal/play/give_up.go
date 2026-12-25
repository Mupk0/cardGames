package play

import (
	"context"
	"time"

	"github.com/Mupk0/cardsGo/internal/apperr"
	"github.com/Mupk0/cardsGo/internal/util"
)

// GiveUp processes a player's surrender action.
// It ends the game, assigns a loss to the surrendering player and a win to the opponent(s),
// updates statistics, and broadcasts the final game state. It returns true if this call has finished the
// game: ratings have changed, so the lobby must be updated.
func (s *Service) GiveUp(ctx context.Context, playerID string) (finished bool) {
	// Verify player is still connected
	if !s.conns.IsConnected(playerID) {
		util.LogWarnContext(ctx, "Player not connected in GiveUp", "player_id", playerID)
		return false
	}

	// Find active game
	gameState, gameID, unlock := s.lockPlayerGame(ctx, playerID)
	if gameState == nil {
		util.LogWarnContext(ctx, "Player not in any active game", "player_id", playerID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.NoActiveGame, "No active game found"))
		return false
	}
	defer unlock()
	util.LogInfoContext(ctx, "Processing give up", "player_id", playerID, "game_id", gameID)

	// Check if already finished
	if gameState.Finished {
		// The opponent finished the game first and has already broadcast the result.
		util.LogInfoContext(ctx, "Give up ignored: game already finished", "player_id", playerID, "game_id", gameID)
		return false
	}

	// Find player in game
	givingUpPlayer := findPlayerInGame(gameState, playerID)
	if givingUpPlayer == nil {
		util.LogWarnContext(ctx, "Player not found in game", "player_id", playerID, "game_id", gameID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.NoActiveGame, "Player not found in game"))
		return false
	}

	// Process give up
	loserID := playerID
	if err := s.finishGame(ctx, gameState, loserID, reasonGiveUp); err != nil {
		util.LogErrorContext(ctx, "Error saving game after give up", err, "game_id", gameID, "player_id", playerID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Error processing give up"))
		return false
	}

	// Broadcast to all players with delay to ensure message delivery
	for _, p := range gameState.Players {
		// Check for context cancellation
		select {
		case <-ctx.Done():
			return true
		default:
		}
		// Small delay between broadcasts
		select {
		case <-ctx.Done():
			return true
		case <-time.After(50 * time.Millisecond):
		}
		s.sendState(ctx, p.ID, gameState)
		util.LogDebugContext(ctx, "Broadcasting final state", "game_id", gameID, "player_id", p.ID)
	}
	util.LogInfoContext(ctx, "Give up processed", "player_id", playerID, "game_id", gameID)
	return true
}
