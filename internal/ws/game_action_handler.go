// Package ws handles WebSocket message handlers for game action operations.
package ws

import (
	"context"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/util"
)

// handleGiveUp processes a player's surrender action.
// It ends the game, assigns a loss to the surrendering player and a win to the opponent(s),
// updates statistics, and broadcasts the final game state.
func handleGiveUp(ctx context.Context, playerID string) {
	// Verify player is still connected
	connections.Lock()
	c := connections.connections[playerID]
	connections.Unlock()

	if c == nil {
		util.LogWarn("Player not connected in handleGiveUp", "player_id", playerID)
		return
	}

	// Find active game
	gameState, gameID := findPlayerGame(ctx, playerID)
	if gameState == nil || gameID == "" {
		util.LogWarn("Player not in any active game", "player_id", playerID)
		sendErrorToPlayer(ctx, playerID, "No active game found")
		return
	}
	util.LogInfo("Processing give up", "player_id", playerID, "game_id", gameID)

	// Ensure game state exists
	_, isNew := ensureGameStateInitialized(gameID, gameState)
	if isNew {
		util.LogInfo("Initialized game state in handleGiveUp", "game_id", gameID)
	}

	// Check if already finished
	if gameState.Finished {
		util.LogWarn("Game already finished in handleGiveUp", "game_id", gameID, "player_id", playerID)
		sendErrorToPlayer(ctx, playerID, "Game is already finished")
		return
	}

	// Find player in game
	givingUpPlayer := findPlayerInGame(gameState, playerID)
	if givingUpPlayer == nil {
		util.LogWarn("Player not found in game", "player_id", playerID, "game_id", gameID)
		sendErrorToPlayer(ctx, playerID, "Player not found in game")
		return
	}

	// Process give up
	loserID := playerID
	gameState.Finished = true
	gameState.WinnerID = loserID
	gameState.CurrentPlayerID = ""
	gameState.AttackerID = ""
	gameState.DefenderID = ""
	gameState.Phase = gameLogic.PhaseFinished

	// Clear game state
	clearGameState(gameID)
	gameState.PendingAttacks = make([]string, 0)

	// Save game
	if err := db.SaveGame(ctx, gameState); err != nil {
		util.LogError("Error saving game after give up", err, "game_id", gameID, "player_id", playerID)
		sendErrorToPlayer(ctx, playerID, "Error processing give up")
		return
	}

	// Update statistics
	updatePlayerStatistics(gameState, loserID)
	util.LogInfo("Updated statistics after give up", "loser_id", loserID, "game_id", gameID)

	// Broadcast to all players with delay to ensure message delivery
	for _, p := range gameState.Players {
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
		broadcastGameState(ctx, p.ID, gameID)
		util.LogDebug("Broadcasting final state", "game_id", gameID, "player_id", p.ID)
	}
	// Broadcast lobby update to all remaining connected players
	broadcastLobby(ctx)

	util.LogInfo("Give up processed", "player_id", playerID, "game_id", gameID)
}

