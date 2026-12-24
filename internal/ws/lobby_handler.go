// Package ws handles WebSocket message handlers for lobby-related operations.
package ws

import (
	"context"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
)

// handleSetReady processes a player's ready status update in the lobby.
// Players join the lobby not ready; "ready": true starts the search for an opponent.
func handleSetReady(ctx context.Context, playerID string, ready bool) {
	if ready {
		activeID, err := GetActiveGameForPlayer(ctx, playerID)
		if err != nil {
			util.LogErrorContext(ctx, "Error checking active game before set_ready", err, "player_id", playerID)
			sendErrorToPlayer(ctx, playerID, "Could not verify game state; try again")
			return
		}
		if activeID != "" {
			sendErrorToPlayer(ctx, playerID, "You already have an active game. Finish it or rejoin before searching for a new match.")
			return
		}
	}
	if err := db.LobbyUpsert(ctx, playerID, ready); err != nil {
		util.LogErrorContext(ctx, "Error updating lobby status", err, "player_id", playerID, "ready", ready)
	}
	broadcastLobby(ctx)
	// Try to start game if enough players are ready
	startMatchesSoon()
}

// handleLeaveLobby removes player from lobby immediately.
func handleLeaveLobby(ctx context.Context, playerID string) {
	// Cancel any pending disconnect timer since user explicitly left
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.timers[playerID]; exists && timer != nil {
		timer.Stop()
		delete(pendingDisconnects.timers, playerID)
		util.LogDebugContext(ctx, "Cancelled pending disconnect timer", "player_id", playerID)
	}
	pendingDisconnects.Unlock()

	// Remove from lobby immediately
	if err := db.LobbyRemove(ctx, playerID); err != nil {
		util.LogErrorContext(ctx, "Error removing player from lobby", err, "player_id", playerID)
	} else {
		util.LogInfoContext(ctx, "Player left lobby", "player_id", playerID)
	}

	// Update connected flag to false
	updatePlayerConnected(ctx, playerID, false)

	// Broadcast lobby update to all remaining players
	broadcastLobby(ctx)
}
