// Package ws helper functions for connection management and health checking.
package ws

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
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
	connections.Lock()
	playerIDs := make([]string, 0, len(connections.connections))
	for playerID := range connections.connections {
		playerIDs = append(playerIDs, playerID)
	}
	connections.Unlock()

	if len(playerIDs) == 0 {
		util.LogDebug("Connection check: No active connections")
		return
	}

	util.LogDebug("Connection check started", "total_connections", len(playerIDs))

	healthyCount := 0
	unhealthyCount := 0

	for _, playerID := range playerIDs {
		connections.Lock()
		conn := connections.connections[playerID]
		connections.Unlock()

		if conn == nil {
			unhealthyCount++
			util.LogWarn("Connection is nil", "player_id", playerID)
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
		username := getUsernameForPlayerID(playerID)

		if isHealthy {
			healthyCount++
			util.LogDebug("Connection healthy", "player_id", playerID, "username", username, "game_info", gameInfo)
		} else {
			unhealthyCount++
			util.LogWarn("Connection unhealthy", "player_id", playerID, "username", username, "game_info", gameInfo)
			// Clean up unhealthy connection
			util.LogInfo("Cleaning up unhealthy connection", "player_id", playerID)
			cleanupConnection(playerID)
		}
	}

	util.LogInfo("Connection check summary", 
		"healthy", healthyCount, 
		"unhealthy", unhealthyCount, 
		"total", len(playerIDs))
}

// sendToPlayer sends a message to a specific player via WebSocket.
// Uses optimized JSON marshaling for better performance.
func sendToPlayer(playerID string, data map[string]interface{}) {
	connections.Lock()
	c := connections.connections[playerID]
	connections.Unlock()

	if c == nil {
		return
	}

	b, err := util.MarshalJSON(data)
	if err != nil {
		util.LogError("Error marshaling message", err, "player_id", playerID)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogError("Error writing message", err, "player_id", playerID)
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

// sendGameStateMessage sends a game state message using the optimized structure.
// This is more efficient than using map[string]interface{}.
func sendGameStateMessage(playerID string, msg *GameStateMessage) {
	connections.Lock()
	c := connections.connections[playerID]
	connections.Unlock()

	if c == nil {
		return
	}

	b, err := util.MarshalJSON(msg)
	if err != nil {
		util.LogError("Error marshaling game state message", err, "player_id", playerID)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogError("Error writing game state message", err, "player_id", playerID)
		cleanupConnection(playerID)
	}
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
		util.LogError("Error loading game", err, "game_id", gameID)
		return nil, ""
	}

	return gameState, gameID
}

// getUsernameForPlayerID retrieves the username for a given player ID.
// Returns the username if found, otherwise returns the player ID as fallback.
// Uses cached lookups to reduce database queries.
func getUsernameForPlayerID(playerID string) string {
	userID, err := auth.GetUserIDFromPlayerIDCached(db.GetConn(), playerID)
	if err != nil {
		return playerID // Fallback to player ID
	}
	user, err := auth.GetUserByIDCached(db.GetConn(), userID)
	if err != nil {
		return playerID // Fallback to player ID
	}
	return user.Username
}

// clearGameState clears the in-memory game state for a given game ID.
// This is used when a game finishes or is reset.
func clearGameState(gameID string) {
	gameStates.Lock()
	defer gameStates.Unlock()
	gs, exists := gameStates.states[gameID]
	if exists && gs != nil {
		gs.Lock()
		gs.attackCards = make(map[string]string)
		gs.pendingAttacks = make([]string, 0)
		gs.Unlock()
	}
}

// ensureGameStateInitialized ensures that a GameState exists in memory for the given gameID.
// If it doesn't exist, it creates one with pending attacks synced from the database.
// Returns the GameState and whether it was newly created.
func ensureGameStateInitialized(gameID string, gameModel *db.GameModel) (*GameState, bool) {
	gameStates.Lock()
	defer gameStates.Unlock()

	gs, exists := gameStates.states[gameID]
	if !exists {
		// Load pending attacks from database
		pendingAttacksFromDB := make([]string, len(gameModel.PendingAttacks))
		copy(pendingAttacksFromDB, gameModel.PendingAttacks)
		gs = &GameState{
			attackCards:    make(map[string]string),
			pendingAttacks: pendingAttacksFromDB,
			round:          gameModel.CurrentRound,
		}
		gameStates.states[gameID] = gs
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
		util.LogInfo("WebSocket connection authenticated", "username", claims.Username, "user_id", claims.UserID)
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
	util.LogInfo("WebSocket connection using player_id", "player_id", playerID)
	return playerID, nil
}

// updatePlayerStatistics updates win/loss statistics for all players in a game.
// loserID is the player who lost (gets a loss), all others get wins.
// Uses batched updates for better performance.
func updatePlayerStatistics(gameState *db.GameModel, loserID string) {
	// Collect all user ID mappings first
	userIDMap := make(map[string]string) // playerID -> userID
	for _, p := range gameState.Players {
		userID, err := auth.GetUserIDFromPlayerIDCached(db.GetConn(), p.ID)
		if err != nil {
			util.LogError("Error getting user ID for player", err, "player_id", p.ID)
			continue
		}
		userIDMap[p.ID] = userID
	}

	// Build batched update map
	updates := make(map[string]auth.UserStatUpdate)
	for _, p := range gameState.Players {
		userID, exists := userIDMap[p.ID]
		if !exists {
			continue
		}

		if p.ID == loserID {
			// Loser gets a loss
			updates[userID] = auth.UserStatUpdate{
				Wins:   0,
				Losses: 1,
			}
		} else {
			// Others get wins
			updates[userID] = auth.UserStatUpdate{
				Wins:   1,
				Losses: 0,
			}
		}
	}

	// Perform batched update
	if len(updates) > 0 {
		if err := auth.BatchUpdateUserStats(db.GetConn(), updates); err != nil {
			util.LogError("Error in batched stats update", err, "player_count", len(gameState.Players))
			// Fallback to individual updates if batch fails
			for _, p := range gameState.Players {
				userID, exists := userIDMap[p.ID]
				if !exists {
					continue
				}
				if p.ID == loserID {
					if err := auth.IncrementLoss(db.GetConn(), userID); err != nil {
						util.LogError("Error incrementing loss (fallback)", err, "player_id", p.ID, "user_id", userID)
					}
				} else {
					if err := auth.IncrementWin(db.GetConn(), userID); err != nil {
						util.LogError("Error incrementing win (fallback)", err, "player_id", p.ID, "user_id", userID)
					}
				}
			}
		}
	}
}
