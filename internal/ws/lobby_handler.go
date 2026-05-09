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
	if ready {
		activeID, err := GetActiveGameForPlayer(ctx, playerID)
		if err != nil {
			util.LogError("Error checking active game before set_ready", err, "player_id", playerID)
			sendErrorToPlayer(ctx, playerID, "Could not verify game state; try again")
			return
		}
		if activeID != "" {
			sendErrorToPlayer(ctx, playerID, "You already have an active game. Finish it or rejoin before searching for a new match.")
			return
		}
	}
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
			gameIDs, err := lobby.TryStartGame()
			if err != nil {
				util.LogError("Error trying to start game from set_ready", err)
				return
			}
			for _, gameID := range gameIDs {
				util.LogInfo("Game started from set_ready", "game_id", gameID)
				gameState, err := db.LoadGame(ctx, gameID)
				if err != nil {
					util.LogError("Error reloading game", err, "game_id", gameID)
					continue
				}
				if gameState.Finished {
					continue
				}
				ensureGameStateInitialized(gameID, gameState)
				sendNewGameEvent(ctx, gameState, gameID)
			}
			if len(gameIDs) > 0 {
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
