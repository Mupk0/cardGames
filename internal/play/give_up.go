package play

import (
	"context"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/util"
)

// GiveUp processes a player's surrender action.
// It ends the game, assigns a loss to the surrendering player and a win to the opponent(s),
// updates statistics, and broadcasts the final game state.
func (s *Service) GiveUp(ctx context.Context, playerID string) {
	// Verify player is still connected
	if !s.conns.IsConnected(playerID) {
		util.LogWarnContext(ctx, "Player not connected in GiveUp", "player_id", playerID)
		return
	}

	// Find active game
	gameState, gameID, unlock := s.lockPlayerGame(ctx, playerID)
	if gameState == nil {
		util.LogWarnContext(ctx, "Player not in any active game", "player_id", playerID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.NoActiveGame, "No active game found"))
		return
	}
	defer unlock()
	util.LogInfoContext(ctx, "Processing give up", "player_id", playerID, "game_id", gameID)

	// Check if already finished
	if gameState.Finished {
		// The opponent finished the game first and has already broadcast the result.
		util.LogInfoContext(ctx, "Give up ignored: game already finished", "player_id", playerID, "game_id", gameID)
		return
	}

	// Process give up
	loserID := playerID
	event := db.GameEvent{Action: message.FinishReasonGiveUp, PlayerID: playerID}
	if err := s.finishGame(ctx, gameState, loserID, message.FinishReasonGiveUp, event); err != nil {
		util.LogErrorContext(ctx, "Error saving game after give up", err, "game_id", gameID, "player_id", playerID)
		s.conns.SendError(ctx, playerID, apperr.New(apperr.ServerError, "Error processing give up"))
		return
	}

	table := s.table(ctx, gameState)
	s.sendToWatchers(ctx, gameState, table)
	// Broadcast to all players with delay to ensure message delivery
	for _, id := range gameState.PlayerIDs {
		// Check for context cancellation
		select {
		case <-ctx.Done():
			return
		default:
		}
		// Small delay between broadcasts
		select {
		case <-ctx.Done():
			return
		case <-time.After(50 * time.Millisecond):
		}
		s.sendState(ctx, id, gameState, table)
		util.LogDebugContext(ctx, "Broadcasting final state", "game_id", gameID, "player_id", id)
	}
	util.LogInfoContext(ctx, "Give up processed", "player_id", playerID, "game_id", gameID)
}
