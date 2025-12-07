// Package ws handles WebSocket message handlers for game state queries.
package ws

import (
	"context"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
)

// handleGetGameState processes a request to get the current game state.
// If gameID is provided, it loads that specific game. Otherwise, it finds the player's active game.
func handleGetGameState(ctx context.Context, playerID string, gameID string) {
	if gameID != "" {
		gameState, err := db.LoadGame(ctx, gameID)
		if err != nil {
			sendErrorToPlayer(ctx, playerID, "Game not found")
			return
		}
		// Check if game is finished - don't allow reconnection to finished games
		if gameState != nil && gameState.Finished {
			sendErrorToPlayer(ctx, playerID, "Cannot reconnect to finished game")
			util.LogWarn("Player tried to get state for finished game", "player_id", playerID, "game_id", gameID)
			// Remove player from game_players table for this finished game
			if err := db.RemovePlayerFromGame(ctx, playerID, gameID); err != nil {
				util.LogError("Error removing player from finished game", err, "player_id", playerID, "game_id", gameID)
			}
			return
		}
		// Ensure game state is initialized before sending
		_, isNew := ensureGameStateInitialized(gameID, gameState)
		if isNew && gameState != nil {
			util.LogInfo("Initialized game state on get_game_state request", "game_id", gameID, "pending_attacks", len(gameState.PendingAttacks))
		}
		broadcastGameState(ctx, playerID, gameID)
	}
}

// handleGetActiveGame sends the active game ID for the current player via WebSocket.
func handleGetActiveGame(ctx context.Context, playerID string) {
	gameID, err := GetActiveGameForPlayer(ctx, playerID)
	if err != nil {
		sendErrorToPlayer(ctx, playerID, err.Error())
		return
	}

		sendToPlayer(ctx, playerID, map[string]interface{}{
		"type": "active_game",
		"data": map[string]interface{}{
			"game_id": gameID,
		},
	})
}
