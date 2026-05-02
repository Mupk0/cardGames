// Package ws handles WebSocket connections for real-time game communication.
package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
)

const (
	// CloseCodeTokenExpired is the WebSocket close code for token expiration (4000-4999 range for application-specific codes)
	CloseCodeTokenExpired = 4001
	// CloseCodeRateLimited is sent when the client exceeds the per-connection message rate.
	CloseCodeRateLimited = 4002
	// CloseCodeSessionReplaced is sent when the account signed in elsewhere and this access token is no longer valid.
	CloseCodeSessionReplaced = 4003
)

type accessTokenState int

const (
	accessTokenOK accessTokenState = iota
	accessTokenExpiredOrInvalid
	accessTokenSessionReplaced
)

// wsHandlerConnID assigns a unique id per WebSocket handler so stale defers do not remove a newer connection.
var wsHandlerConnID int64

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true }, // Default: allow all (will be overridden by InitWebSocketUpgrader)
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// WebSocketConfig holds WebSocket-related configuration values
type WebSocketConfig struct {
	ReconnectGracePeriod time.Duration
	WriteWait            time.Duration
	PongWait             time.Duration
	PingPeriod           time.Duration // Calculated as (PongWait * 9) / 10
	MaxMessageSize       int64
	TurnTimeoutDuration  time.Duration
	// MessageRateLimiter: average messages per second (0 = no limit); burst is separate
	MessagesPerSec float64
	MessageBurst   int
}

var wsConfig = WebSocketConfig{
	ReconnectGracePeriod: 5 * time.Second,  // Default, will be overridden by InitWebSocketConfig
	WriteWait:            10 * time.Second, // Default, will be overridden by InitWebSocketConfig
	PongWait:             60 * time.Second, // Default, will be overridden by InitWebSocketConfig
	PingPeriod:           54 * time.Second, // Default, will be overridden by InitWebSocketConfig
	MaxMessageSize:       512,              // Default, will be overridden by InitWebSocketConfig
	TurnTimeoutDuration:  30 * time.Second, // Default, will be overridden by InitWebSocketConfig
}

// connections stores active WebSocket connections: map[playerID]*SafeConnect
var connections = struct {
	sync.Mutex
	connections map[string]*SafeConnect
}{connections: make(map[string]*SafeConnect)}

// pendingDisconnects stores timers for pending disconnections: map[playerID]*time.Timer
// Used to give players time to reconnect before removing from lobby
var pendingDisconnects = struct {
	sync.Mutex
	timers map[string]*time.Timer
}{timers: make(map[string]*time.Timer)}

// InitWebSocketConfig initializes WebSocket configuration from the provided config.
// This should be called during application startup.
func InitWebSocketConfig(reconnectGracePeriod, writeWait, pongWait time.Duration, maxMessageSize int64, turnTimeoutDuration time.Duration, messagesPerSec float64, messageBurst int) {
	wsConfig.ReconnectGracePeriod = reconnectGracePeriod
	wsConfig.WriteWait = writeWait
	wsConfig.PongWait = pongWait
	wsConfig.PingPeriod = (pongWait * 9) / 10 // Ping period must be less than pong wait
	wsConfig.MaxMessageSize = maxMessageSize
	wsConfig.TurnTimeoutDuration = turnTimeoutDuration
	wsConfig.MessagesPerSec = messagesPerSec
	wsConfig.MessageBurst = messageBurst
}

// InitWebSocketUpgrader initializes the WebSocket upgrader with allowed origins.
// This should be called during application startup.
func InitWebSocketUpgrader(allowedOrigins []string) {
	originMap := make(map[string]bool)
	for _, origin := range allowedOrigins {
		originMap[origin] = true
	}

	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			origin := r.Header.Get("Origin")
			if origin == "" {
				// Allow connections without Origin header (e.g., same-origin, mobile apps)
				return true
			}
			if originMap[origin] {
				return true
			}
			// Same-host fallback: static UI and /ws are served by the same server (e.g. LAN IP).
			if u, err := url.Parse(origin); err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host) {
				return true
			}
			util.LogWarn("WebSocket origin rejected", "origin", origin, "host", r.Host)
			return false
		},
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}
}

// WebSocketHandler handles WebSocket connection upgrades and manages the connection lifecycle.
// It validates JWT tokens, upgrades HTTP connections to WebSocket, and starts
// goroutines for reading messages and sending pings. The token can be provided
// either as a query parameter (?token=...) or in the Authorization header.
// JWT token is required - no backward compatibility with player_id.
func WebSocketHandler(w http.ResponseWriter, r *http.Request) {
	// Extract context from request for cancellation and timeouts
	ctx := r.Context()

	playerID, tokenString, err := extractPlayerID(r)

	if err != nil {
		util.LogError("Error extracting player ID", err)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}

	clientIP := WSClientIP(r)

	connections.Lock()
	oldForProbe := connections.connections[playerID]
	connections.Unlock()
	if !wsProbeIP(clientIP, oldForProbe) {
		util.LogWarn("WebSocket per-IP connection limit exceeded", "ip", clientIP, "player_id", playerID)
		http.Error(w, "Too many connections from this address. Try again later.", http.StatusTooManyRequests)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		util.LogError("WebSocket upgrade error", err, "player_id", playerID)
		return
	}

	connID := atomic.AddInt64(&wsHandlerConnID, 1)

	connections.Lock()
	// Check if player had an existing connection (indicates reconnection)
	hadExistingConnection := false
	var replaced *SafeConnect
	if oldConn, exists := connections.connections[playerID]; exists && oldConn != nil {
		hadExistingConnection = true
		replaced = oldConn
		newClaims, errNew := auth.ValidateToken(tokenString)
		oldClaims, errOld := auth.ValidateToken(oldConn.Token)
		supersede := errNew == nil && errOld == nil && oldClaims.AuthSessionID != newClaims.AuthSessionID
		if supersede {
			msg, _ := json.Marshal(map[string]interface{}{
				"type":    "error",
				"message": "You signed in from another device. This session has ended.",
			})
			oldConn.Mu.Lock()
			_ = oldConn.Conn.SetWriteDeadline(time.Now().Add(wsConfig.WriteWait))
			_ = oldConn.Conn.WriteMessage(websocket.TextMessage, msg)
			closeMsg := websocket.FormatCloseMessage(CloseCodeSessionReplaced, "Session replaced")
			_ = oldConn.Conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(wsConfig.WriteWait))
			_ = oldConn.Conn.Close()
			oldConn.Mu.Unlock()
		} else {
			_ = oldConn.Conn.Close()
		}
	}
	connections.connections[playerID] = &SafeConnect{
		Conn:     conn,
		Token:    tokenString,
		ClientIP: clientIP,
		ConnID:   connID,
	}
	connections.Unlock()
	wsCommitIP(replaced, clientIP)

	defer cleanupConnection(playerID, connID)

	// Cancel any pending disconnect timer if player reconnects
	wasReconnecting := false
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.timers[playerID]; exists && timer != nil {
		timer.Stop()
		delete(pendingDisconnects.timers, playerID)
		wasReconnecting = true
		util.LogInfo("Player reconnected, cancelled pending disconnect", "player_id", playerID)
	}
	pendingDisconnects.Unlock()

	// If player had an existing connection, treat it as a reconnection
	// This handles the case where reconnection happens before the disconnect timer is set
	if hadExistingConnection && !wasReconnecting {
		wasReconnecting = true
		util.LogDebug("Detected reconnection from existing connection", "player_id", playerID)
	}

	// Update connected flag in database
	updatePlayerConnected(ctx, playerID, true)

	// Configure connection
	_ = conn.SetReadDeadline(time.Now().Add(wsConfig.PongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(wsConfig.PongWait))
		return nil
	})
	conn.SetReadLimit(wsConfig.MaxMessageSize)

	// Check if player has an active game (only non-finished games)
	activeGameID, err := GetActiveGameForPlayer(ctx, playerID)
	if err == nil && activeGameID != "" {
		// Verify the game is not finished (double-check)
		gameState, err := db.LoadGame(ctx, activeGameID)
		if err != nil {
			util.LogError("Error loading game on reconnect", err, "player_id", playerID, "game_id", activeGameID)
			// Fall through to lobby
		} else if gameState.Finished {
			util.LogWarn("Player tried to reconnect to finished game", "player_id", playerID, "game_id", activeGameID)
			// Game is finished, don't reconnect - clear the game from player's session
			// Remove player from game_players table for this finished game
			if err := db.RemovePlayerFromGame(ctx, playerID, activeGameID); err != nil {
				util.LogError("Error removing player from finished game", err, "player_id", playerID, "game_id", activeGameID)
			}
			// Fall through to lobby
		} else {
			// Player has an active non-finished game, send game state immediately
			util.LogInfo("Player reconnected to active game", "player_id", playerID, "game_id", activeGameID, "was_reconnecting", wasReconnecting)
			subscribeForWebSocketEvents(ctx, conn, playerID)

			// Ensure game state is initialized in memory
			gs, isNew := ensureGameStateInitialized(activeGameID, gameState)
			if isNew {
				util.LogInfo("Initialized game state on reconnect", "game_id", activeGameID, "pending_attacks", len(gs.pendingAttacks))
			} else if len(gameState.PendingAttacks) > 0 {
				util.LogInfo("Synced pending attacks from database on reconnect", "game_id", activeGameID, "pending_attacks", len(gameState.PendingAttacks))
			}

			// Only send new_game event if this is NOT a reconnection (wasReconnecting is false)
			// If wasReconnecting is true, the player was already in the game and just reconnected,
			// so we should only send the game state, not the new_game event
			if !wasReconnecting {
				// Send new_game event first so client knows which game to display
				// This notifies the frontend that the user has an active game
				util.LogDebug("Sending new_game event to player connecting to active game", "player_id", playerID, "game_id", activeGameID)
				notifyNewGame(ctx, playerID, activeGameID)
			} else {
				util.LogDebug("Skipping new_game event for reconnecting player", "player_id", playerID, "game_id", activeGameID)
			}
			// Send full game state immediately after reconnect
			// Use a small delay to ensure client WebSocket is fully ready to receive messages
			go func() {
				select {
				case <-ctx.Done():
					return
				case <-appCtx.Done():
					return
				case <-time.After(100 * time.Millisecond):
					util.LogDebug("Sending game_state to reconnected player", "player_id", playerID, "game_id", activeGameID)
					broadcastGameStateIfActive(ctx, playerID, activeGameID)
				}
			}()
			// Don't add to lobby if they have an active game
			return
		}
	}

	// No active game or game is finished - add to lobby
	if err := db.LobbyUpsert(ctx, playerID, false); err != nil {
		util.LogError("Error upserting player to lobby", err, "player_id", playerID)
	} else {
		util.LogInfo("Player joined lobby and set as ready", "player_id", playerID)
	}
	// Broadcast lobby update to all connected players
	broadcastLobby(ctx)
	// Try to start a game if enough players are ready
	// Use a goroutine to avoid blocking the connection handler
	go func() {
		// Small delay to ensure both players are fully connected
		select {
		case <-ctx.Done():
			return
		case <-appCtx.Done():
			return
		case <-time.After(200 * time.Millisecond):
			if gameID, err := lobby.TryStartGame(); err == nil && gameID != "" {
				util.LogInfo("Game started, notifying all players", "game_id", gameID)
				// Game started! Notify all players
				// Load game to get the latest state (with attacker/defender set and pending attacks)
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
				// Send new_game event to each player if connected
				sendNewGameEvent(ctx, gameState, gameID)
				// Broadcast lobby update after game starts (players removed from lobby)
				broadcastLobby(ctx)
			} else if err != nil {
				util.LogError("Error trying to start game", err)
			}
		}
	}()
	// Subscribe for events
	subscribeForWebSocketEvents(ctx, conn, playerID)
}

// checkAccessTokenState validates the JWT and auth session for a connection.
func checkAccessTokenState(ctx context.Context, playerID string) accessTokenState {
	connections.Lock()
	conn := connections.connections[playerID]
	connections.Unlock()

	if conn == nil {
		util.LogWarn("Connection not found for access token check", "player_id", playerID)
		return accessTokenOK
	}

	if conn.Token == "" {
		util.LogWarn("JWT token missing for connection", "player_id", playerID)
		return accessTokenExpiredOrInvalid
	}

	claims, err := auth.ValidateToken(conn.Token)
	if err != nil {
		util.LogWarn("JWT token expired or invalid", "player_id", playerID, "error", err)
		return accessTokenExpiredOrInvalid
	}

	if err := auth.ValidateAccessSession(ctx, db.Conn, claims.UserID, claims.AuthSessionID); err != nil {
		util.LogWarn("JWT session invalidated", "player_id", playerID, "error", err)
		return accessTokenSessionReplaced
	}

	return accessTokenOK
}

// disconnectRateLimited closes the connection after repeated message rate violations.
func disconnectRateLimited(ctx context.Context, playerID string) {
	util.LogWarn("Disconnecting user due to message rate limit", "player_id", playerID)
	connections.Lock()
	conn := connections.connections[playerID]
	var expectID int64
	if conn != nil {
		expectID = conn.ConnID
	}
	connections.Unlock()
	if conn == nil {
		return
	}
	sendErrorToPlayer(ctx, playerID, "Message rate limit exceeded. Slow down or reconnect.")
	conn.Mu.Lock()
	closeMsg := websocket.FormatCloseMessage(CloseCodeRateLimited, "Rate limited")
	_ = conn.Conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(wsConfig.WriteWait))
	_ = conn.Conn.Close()
	conn.Mu.Unlock()
	cleanupConnectionWithoutClose(playerID, expectID)
}

// disconnectExpiredUser disconnects a user whose JWT token has expired.
// It closes the WebSocket connection with a specific close code that the frontend can detect.
func disconnectExpiredUser(ctx context.Context, playerID string) {
	util.LogInfo("Disconnecting user due to expired JWT token", "player_id", playerID)

	connections.Lock()
	conn := connections.connections[playerID]
	var expectID int64
	if conn != nil {
		expectID = conn.ConnID
	}
	connections.Unlock()

	if conn == nil {
		return
	}

	// Send error message to client before disconnecting (if possible)
	sendErrorToPlayer(ctx, playerID, "Your session has expired. Please log in again.")

	// Close connection with specific close code for token expiration
	// This allows the frontend to detect the reason for disconnection
	conn.Mu.Lock()
	closeMsg := websocket.FormatCloseMessage(CloseCodeTokenExpired, "Token expired")
	_ = conn.Conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(wsConfig.WriteWait))
	_ = conn.Conn.Close()
	conn.Mu.Unlock()

	// Cleanup connection (remove from map, etc.)
	cleanupConnectionWithoutClose(playerID, expectID)
}

// disconnectSessionReplacedUser closes the connection when the account logged in elsewhere (auth_session_id bumped).
func disconnectSessionReplacedUser(ctx context.Context, playerID string) {
	util.LogInfo("Disconnecting user due to session replaced (login elsewhere)", "player_id", playerID)

	connections.Lock()
	conn := connections.connections[playerID]
	var expectID int64
	if conn != nil {
		expectID = conn.ConnID
	}
	connections.Unlock()

	if conn == nil {
		return
	}

	sendErrorToPlayer(ctx, playerID, "You signed in from another device. This session has ended.")

	conn.Mu.Lock()
	closeMsg := websocket.FormatCloseMessage(CloseCodeSessionReplaced, "Session replaced")
	_ = conn.Conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(wsConfig.WriteWait))
	_ = conn.Conn.Close()
	conn.Mu.Unlock()

	cleanupConnectionWithoutClose(playerID, expectID)
}

// subscribeForWebSocketEvents subscribes to WebSocket events and handles message routing.
func subscribeForWebSocketEvents(ctx context.Context, conn *websocket.Conn, playerID string) {
	// Start ping ticker
	ticker := time.NewTicker(wsConfig.PingPeriod)
	defer ticker.Stop()
	burst := wsConfig.MessageBurst
	if burst <= 0 && wsConfig.MessagesPerSec > 0 {
		burst = int(wsConfig.MessagesPerSec) + 10
		if burst < 5 {
			burst = 5
		}
	}
	var msgLimiter *rate.Limiter
	if wsConfig.MessagesPerSec > 0 {
		msgLimiter = rate.NewLimiter(rate.Limit(wsConfig.MessagesPerSec), burst)
	}
	// Start reader goroutine
	done := make(chan struct{})
	go func() {
		defer close(done)
		rateStrikes := 0
		// Use the raw connection for reading (reading is safe without mutex as it's single-threaded per connection)
		// The SafeConnect mutex is only needed for writes which can happen concurrently
		for {
			// Check for context cancellation
			select {
			case <-ctx.Done():
				util.LogDebug("Context cancelled, stopping message reader", "player_id", playerID)
				return
			default:
			}

			_, msg, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					util.LogError("WebSocket read error", err, "player_id", playerID)
				}
				return
			}

			if msgLimiter != nil && !msgLimiter.Allow() {
				rateStrikes++
				sendErrorToPlayer(ctx, playerID, "Too many messages. Slow down.")
				if rateStrikes >= 5 {
					disconnectRateLimited(ctx, playerID)
					return
				}
				continue
			}
			rateStrikes = 0

			var m WebSocketMessage
			// Use standard json.Unmarshal for incoming messages (less frequent than outgoing)
			if err := json.Unmarshal(msg, &m); err != nil {
				util.LogError("Error unmarshalling message", err, "player_id", playerID)
				sendErrorToPlayer(ctx, playerID, "Message must be valid JSON (a single object such as {\"type\":\"play_card\", ...})")
				continue
			}

			// Validate message structure and fields
			if err := ValidateWebSocketMessage(m); err != nil {
				util.LogWarn("Invalid message received", "player_id", playerID, "error", err, "message", m)
				sendErrorToPlayer(ctx, playerID, err.Error())
				continue
			}

			t := m["type"].(string)
			util.LogDebug("Received message", "player_id", playerID, "message_type", t)

			switch checkAccessTokenState(ctx, playerID) {
			case accessTokenSessionReplaced:
				disconnectSessionReplacedUser(ctx, playerID)
				return
			case accessTokenExpiredOrInvalid:
				disconnectExpiredUser(ctx, playerID)
				return
			}

			switch t {
			case "set_ready":
				// Players are auto-ready when they connect, but this message is still supported
				ready, ok := m["ready"].(bool)
				if !ok {
					// Try to parse as string "true"/"false"
					if readyStr, ok := m["ready"].(string); ok {
						ready = readyStr == "true"
					} else {
						sendErrorToPlayer(ctx, playerID, "Invalid 'ready' field: must be a boolean")
						continue
					}
				}
				handleSetReady(ctx, playerID, ready)
			case "play_card":
				handlePlayCard(ctx, playerID, m)
			case "end_turn":
				util.LogDebug("Handling end_turn", "player_id", playerID)
				handleEndTurn(ctx, playerID)
			case "get_game_state":
				// Validation already done in ValidateWebSocketMessage
				gameID, _ := m["game_id"].(string)
				handleGetGameState(ctx, playerID, gameID)
			case "give_up":
				handleGiveUp(ctx, playerID)
			case "pickup":
				handlePickup(ctx, playerID)
			case "leave_lobby":
				handleLeaveLobby(ctx, playerID)
			case "get_user_info":
				handleGetUserInfo(ctx, playerID)
			case "get_active_game":
				handleGetActiveGame(ctx, playerID)
			default:
				util.LogWarn("Unknown message type", "player_id", playerID, "message_type", t, "message", m)
			}
		}
	}()

	// Handle ping/pong and connection closure
	for {
		select {
		case <-ctx.Done():
			util.LogDebug("Context cancelled, stopping ping ticker", "player_id", playerID)
			return
		case <-done:
			return
		case <-ticker.C:
			switch checkAccessTokenState(ctx, playerID) {
			case accessTokenSessionReplaced:
				disconnectSessionReplacedUser(ctx, playerID)
				return
			case accessTokenExpiredOrInvalid:
				disconnectExpiredUser(ctx, playerID)
				return
			}

			connections.Lock()
			c := connections.connections[playerID]
			connections.Unlock()
			if c == nil {
				return
			}

			c.Mu.Lock()
			if err := c.Conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(wsConfig.WriteWait)); err != nil {
				util.LogError("Error sending ping", err, "player_id", playerID)
				c.Mu.Unlock()
				return
			}
			c.Mu.Unlock()
		}
	}
}

// updatePlayerConnected updates the connected status of a player in the database.
func updatePlayerConnected(ctx context.Context, playerID string, connected bool) {
	if err := db.UpdatePlayerConnected(ctx, playerID, connected); err != nil {
		util.LogError("Error updating connected flag", err, "player_id", playerID, "connected", connected)
	}
}

// removePlayerFromLobby marks the player as disconnected after the grace period.
// Note: The player is already removed from the lobby immediately on disconnect.
// This function is called after the reconnection grace period expires to finalize the disconnect.
func removePlayerFromLobby(playerID string) {
	// Update connected flag to false
	updatePlayerConnected(context.Background(), playerID, false)

	// Player was already removed from lobby on disconnect, so we just log the final cleanup
	util.LogInfo("Player disconnect finalized after grace period", "player_id", playerID)
}

// cleanupConnection handles cleanup when a WebSocket connection is lost.
// It immediately removes the player from the lobby (stops game search) and
// starts a grace period timer (ReconnectGracePeriod) before marking them as disconnected,
// allowing time for reconnection to active games.
func cleanupConnection(playerID string, expectConnID int64) {
	connections.Lock()
	connExists := false
	var connToClose *SafeConnect
	var releaseIP string
	if conn, exists := connections.connections[playerID]; exists {
		if expectConnID != 0 && conn.ConnID != expectConnID {
			connections.Unlock()
			return
		}
		connExists = true
		connToClose = conn
		releaseIP = conn.ClientIP
		delete(connections.connections, playerID)
	}
	connections.Unlock()
	if releaseIP != "" {
		wsReleaseIP(releaseIP)
	}
	// Close connection with mutex protection to avoid race with writes
	if connToClose != nil {
		connToClose.Mu.Lock()
		_ = connToClose.Conn.Close()
		connToClose.Mu.Unlock()
	}
	// Only process cleanup if connection existed
	if connExists {
		// Immediately remove from lobby to stop game search
		// This prevents the player from being matched while disconnected
		ctx := context.Background()
		if err := db.LobbyRemove(ctx, playerID); err != nil {
			util.LogError("Error removing player from lobby on disconnect", err, "player_id", playerID)
		} else {
			util.LogInfo("Player removed from lobby immediately on disconnect", "player_id", playerID)
			// Broadcast lobby update so other players see the change
			broadcastLobby(ctx)
		}
		// Schedule final cleanup after grace period (for marking as disconnected, etc.)
		scheduleLobbyRemoval(playerID)
	}
}

// cleanupConnectionWithoutClose removes a player's connection from the connections map
// without closing it (useful when connection is already closed with a specific close code).
// It immediately removes the player from the lobby (stops game search).
func cleanupConnectionWithoutClose(playerID string, expectConnID int64) {
	connections.Lock()
	connExists := false
	var releaseIP string
	if conn, exists := connections.connections[playerID]; exists {
		if expectConnID != 0 && conn.ConnID != expectConnID {
			connections.Unlock()
			return
		}
		connExists = true
		releaseIP = conn.ClientIP
		delete(connections.connections, playerID)
	}
	connections.Unlock()
	if releaseIP != "" {
		wsReleaseIP(releaseIP)
	}
	// Only process cleanup if connection existed
	if connExists {
		// Immediately remove from lobby to stop game search
		// This prevents the player from being matched while disconnected
		ctx := context.Background()
		if err := db.LobbyRemove(ctx, playerID); err != nil {
			util.LogError("Error removing player from lobby on disconnect", err, "player_id", playerID)
		} else {
			util.LogInfo("Player removed from lobby immediately on disconnect", "player_id", playerID)
			// Broadcast lobby update so other players see the change
			broadcastLobby(ctx)
		}
		// Schedule final cleanup after grace period (for marking as disconnected, etc.)
		scheduleLobbyRemoval(playerID)
	}
}

// scheduleLobbyRemoval schedules removal of the player from the lobby after ReconnectGracePeriod.
func scheduleLobbyRemoval(playerID string) {
	// Check for existing timer and cancel it before creating new one
	pendingDisconnects.Lock()
	if existingTimer, exists := pendingDisconnects.timers[playerID]; exists {
		existingTimer.Stop()
		util.LogDebug("Cancelled existing disconnect timer", "player_id", playerID)
	}
	pendingDisconnects.Unlock()
	// Create a timer to remove player after ReconnectGracePeriod
	timer := time.AfterFunc(wsConfig.ReconnectGracePeriod, func() {
		// Check if player reconnected
		connections.Lock()
		_, stillConnected := connections.connections[playerID]
		connections.Unlock()

		if !stillConnected {
			// Player didn't reconnect, remove from lobby
			removePlayerFromLobby(playerID)
		}
		// Clean up timer entry
		pendingDisconnects.Lock()
		delete(pendingDisconnects.timers, playerID)
		pendingDisconnects.Unlock()
	})
	pendingDisconnects.Lock()
	pendingDisconnects.timers[playerID] = timer
	pendingDisconnects.Unlock()
	util.LogInfo("Player disconnected, grace period started", "player_id", playerID, "grace_period", wsConfig.ReconnectGracePeriod)
}

// extractPlayerID extracts and validates the player ID from the HTTP request.
// It requires a JWT token from query parameter or Authorization header,
// validates it, and returns the user ID and token.
// JWT token is required - no backward compatibility with player_id.
// Returns: (playerID, tokenString, error)
func extractPlayerID(r *http.Request) (string, string, error) {
	// Try to get JWT token from query or header
	tokenString := r.URL.Query().Get("token")
	if tokenString == "" {
		authHeader := r.Header.Get("Authorization")
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			tokenString = authHeader[7:]
		}
	}

	// JWT token is required
	if tokenString == "" {
		return "", "", fmt.Errorf("JWT token required: provide token as query parameter (?token=...) or Authorization header (Bearer ...)")
	}

	// Validate token
	claims, err := auth.ValidateToken(tokenString)
	if err != nil && claims != nil {
		// Token was parsed but invalid (expired, etc.)
		return claims.UserID, "", fmt.Errorf("invalid JWT token: %w", err)
	}

	if err != nil {
		// Token couldn't be parsed at all
		return "", "", fmt.Errorf("invalid JWT token: %w", err)
	}

	if err := util.ValidatePlayerID(claims.UserID); err != nil {
		return "", "", fmt.Errorf("your session has an invalid account id; please sign in again")
	}

	if err := auth.ValidateAccessSession(r.Context(), db.Conn, claims.UserID, claims.AuthSessionID); err != nil {
		return "", "", fmt.Errorf("invalid JWT token: session has ended; please sign in again")
	}

	util.LogInfo("WebSocket connection authenticated", "username", claims.Username, "user_id", claims.UserID)
	return claims.UserID, tokenString, nil
}
