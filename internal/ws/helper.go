// Package ws helper functions for connection management and health checking.
package ws

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/gorilla/websocket"
)

// WebSocketMessage represents a WebSocket message as a map of string keys to interface{} values.
type WebSocketMessage map[string]interface{}

// GameState game state: map[gameID]*GameState

type GameState struct {
	sync.Mutex
	attackCards    map[string]string // attacker card -> defender card (empty if not defended) - committed cards on board
	pendingAttacks []string          // cards selected by attacker but not yet committed (not on board yet)
	round          int
}

// SafeConnect wraps a WebSocket connection with thread-safe access.
type SafeConnect struct {
	Conn *websocket.Conn
	Mu   sync.Mutex
}

// IsHealthy checks if the connection is still active by attempting to send a ping.
func (sc *SafeConnect) IsHealthy() bool {
	if sc == nil || sc.Conn == nil {
		return false
	}
	sc.Mu.Lock()
	defer sc.Mu.Unlock()

	// Try to write a ping to check connection health
	err := sc.Conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(writeWait))
	return err == nil
}

// checkActiveConnectionsPeriodically runs a health check on all active connections every 2 seconds.
func checkActiveConnectionsPeriodically() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		checkActiveConnections()
	}
}

// checkActiveConnections checks the health of all active connections and logs detailed information.
func checkActiveConnections() {
	connects.Lock()
	playerIDs := make([]string, 0, len(connects.m))
	for playerID := range connects.m {
		playerIDs = append(playerIDs, playerID)
	}
	connects.Unlock()

	if len(playerIDs) == 0 {
		log.Printf("🔍 [Connection Check] No active connections")
		return
	}

	log.Printf("🔍 [Connection Check] Checking %d active connection(s)...", len(playerIDs))

	healthyCount := 0
	unhealthyCount := 0

	for _, playerID := range playerIDs {
		connects.Lock()
		conn := connects.m[playerID]
		connects.Unlock()

		if conn == nil {
			unhealthyCount++
			log.Printf("  ❌ Player %s: Connection is nil", playerID)
			continue
		}

		// Check connection health
		isHealthy := conn.IsHealthy()

		// Get game information for this player
		gameID, err := GetActiveGameForPlayer(playerID)
		gameInfo := "No active game"
		if err == nil && gameID != "" {
			gameInfo = fmt.Sprintf("Game: %s", gameID)
		}

		// Get username if available
		username := playerID
		userID, err := auth.GetUserIDFromPlayerID(db.Conn, playerID)
		if err == nil {
			user, err := auth.GetUserByID(db.Conn, userID)
			if err == nil {
				username = user.Username
			}
		}

		if isHealthy {
			healthyCount++
			log.Printf("  ✅ Player %s (%s): Healthy - %s", playerID, username, gameInfo)
		} else {
			unhealthyCount++
			log.Printf("  ❌ Player %s (%s): Unhealthy - %s", playerID, username, gameInfo)
			// Clean up unhealthy connection
			log.Printf("  🧹 Cleaning up unhealthy connection for player %s", playerID)
			cleanupConnection(playerID)
		}
	}

	log.Printf("🔍 [Connection Check] Summary: %d healthy, %d unhealthy (total: %d)", healthyCount, unhealthyCount, len(playerIDs))
}

// sendToPlayer sends a message to a specific player via WebSocket.
func sendToPlayer(playerID string, data map[string]interface{}) {
	connects.Lock()
	c := connects.m[playerID]
	connects.Unlock()

	if c == nil {
		return
	}

	b, err := json.Marshal(data)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		log.Printf("Error writing message to %s: %v", playerID, err)
		// Now safe to call cleanup (no locked mutex)
		cleanupConnection(playerID)
	}
}

// sendErrorToPlayer sends an error message to a specific player via WebSocket.
func sendErrorToPlayer(playerID string, message string) {
	sendToPlayer(playerID, map[string]interface{}{
		"type":    "error",
		"message": message,
	})
}

func findPlayerIndex(gm *db.GameModel, playerID string) int {
	for i, p := range gm.Players {
		if p.ID == playerID {
			return i
		}
	}
	return -1
}

func findPlayerGame(playerID string) (*db.GameModel, string) {
	gameID, err := GetActiveGameForPlayer(playerID)
	if err != nil || gameID == "" {
		return nil, ""
	}

	gameState, err := db.LoadGame(gameID)
	if err != nil {
		log.Printf("Error loading game: %v", err)
		return nil, ""
	}

	return gameState, gameID
}

// ensureGameStateInitialized ensures that a GameState exists in memory for the given gameID.
// If it doesn't exist, it creates one with pending attacks synced from the database.
// Returns the GameState and whether it was newly created.
func ensureGameStateInitialized(gameID string, gameModel *db.GameModel) (*GameState, bool) {
	gameStates.Lock()
	defer gameStates.Unlock()

	gs, exists := gameStates.m[gameID]
	if !exists {
		// Load pending attacks from database
		pendingAttacksFromDB := make([]string, len(gameModel.PendingAttacks))
		copy(pendingAttacksFromDB, gameModel.PendingAttacks)
		gs = &GameState{
			attackCards:    make(map[string]string),
			pendingAttacks: pendingAttacksFromDB,
			round:          gameModel.CurrentRound,
		}
		gameStates.m[gameID] = gs
		return gs, true
	}

	// Game state exists - sync pending attacks from database to ensure consistency
	gs.Lock()
	if len(gameModel.PendingAttacks) > 0 {
		gs.pendingAttacks = make([]string, len(gameModel.PendingAttacks))
		copy(gs.pendingAttacks, gameModel.PendingAttacks)
	}
	gs.Unlock()

	return gs, false
}

// extractPlayerID extracts and validates the player ID from the HTTP request.
// It tries to get a JWT token from query parameter or Authorization header,
// validates it, and returns the user ID. Falls back to player_id query param
// or RemoteAddr for backward compatibility.
func extractPlayerID(r *http.Request) (string, error) {
	// Try to get JWT token from query or header
	tokenString := r.URL.Query().Get("token")
	if tokenString == "" {
		authHeader := r.Header.Get("Authorization")
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			tokenString = authHeader[7:]
		}
	}

	// If token provided, validate it
	if tokenString != "" {
		claims, err := auth.ValidateToken(tokenString)
		if err != nil {
			return "", fmt.Errorf("invalid JWT token: %w", err)
		}
		log.Printf("WebSocket connection authenticated for user: %s", claims.Username)
		return claims.UserID, nil
	}

	// Fallback to player_id query param for backward compatibility
	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		playerID = r.RemoteAddr
	}
	if playerID == "" {
		return "", fmt.Errorf("invalid player ID")
	}
	log.Printf("WebSocket connection using player_id: %s", playerID)
	return playerID, nil
}
