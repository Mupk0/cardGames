// Package ws handles WebSocket message handlers for lobby-related operations.
package ws

import (
	"context"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/example/cardgame-backend/internal/util"
)

// handleSetReady processes a player's ready status update in the lobby.
// This is still supported for backward compatibility, but players are auto-ready when they connect.
func handleSetReady(ctx context.Context, playerID string, ready bool) {
	if err := db.LobbyUpsert(ctx, playerID, ready); err != nil {
		util.LogError("Error updating lobby status", err, "player_id", playerID, "ready", ready)
	}
	broadcastLobby(ctx)
	// Try to start game if enough players are ready
	// Use a goroutine to avoid blocking message handling
	go func() {
		// Small delay to ensure both players are fully connected
		select {
		case <-ctx.Done():
			return
		case <-appCtx.Done():
			return
		case <-time.After(200 * time.Millisecond):
			if gameID, err := lobby.TryStartGame(); err == nil && gameID != "" {
				util.LogInfo("Game started from set_ready", "game_id", gameID)
				// Load game to get the latest state (with attacker/defender set)
				gameState, err := db.LoadGame(ctx, gameID)
				if err != nil {
					util.LogError("Error reloading game", err, "game_id", gameID)
					return
				}
				if gameState.Finished {
					return
				}
				// Initialize game state (will sync pending attacks from database)
				ensureGameStateInitialized(gameID, gameState)

				// send new_game event to each player if connected
				sendNewGameEvent(ctx, gameState, gameID)
				// Broadcast lobby update after game starts (players removed from lobby)
				broadcastLobby(ctx)
			}
		}
	}()
}

// handleLeaveLobby removes player from lobby immediately.
func handleLeaveLobby(ctx context.Context, playerID string) {
	// Cancel any pending disconnect timer since user explicitly left
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.timers[playerID]; exists && timer != nil {
		timer.Stop()
		delete(pendingDisconnects.timers, playerID)
		util.LogDebug("Cancelled pending disconnect timer", "player_id", playerID)
	}
	pendingDisconnects.Unlock()

	// Remove from lobby immediately
	if err := db.LobbyRemove(ctx, playerID); err != nil {
		util.LogError("Error removing player from lobby", err, "player_id", playerID)
	} else {
		util.LogInfo("Player left lobby", "player_id", playerID)
	}

	// Update connected flag to false
	updatePlayerConnected(ctx, playerID, false)

	// Broadcast lobby update to all remaining players
	broadcastLobby(ctx)
}
