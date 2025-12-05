// Package ws handles WebSocket connects for real-time game communication.
// It manages player connects, game state synchronization, lobby updates,
// and all game actions (playing cards, giving up, etc.).
package ws

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/lobby"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/gorilla/websocket"
)

const (
	// ReconnectGracePeriod is the time allowed for a disconnected player to reconnect
	// before being removed from the lobby and marked as disconnected.
	ReconnectGracePeriod = 5 * time.Second
	// Time allowed to write a message to the peer
	writeWait = 10 * time.Second
	// Time allowed to read the next pong message from the peer
	pongWait = 60 * time.Second
	// Send pings to peer with this period (must be less than pongWait)
	pingPeriod = (pongWait * 9) / 10
	// Maximum message size allowed from peer
	maxMessageSize = 512
)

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
			// Check if origin is in allowed list
			return originMap[origin]
		},
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}
}

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true }, // Default: allow all (will be overridden by InitWebSocketUpgrader)
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// active connects: map[playerID]*websocket.Conn
var connects = struct {
	sync.Mutex
	m map[string]*SafeConnect
}{m: make(map[string]*SafeConnect)}

// pending disconnections: map[playerID]*time.Timer
// Used to give players 5 seconds to reconnect before removing from lobby
var pendingDisconnects = struct {
	sync.Mutex
	m map[string]*time.Timer
}{m: make(map[string]*time.Timer)}

var gameStates = struct {
	sync.Mutex
	m map[string]*GameState
}{m: make(map[string]*GameState)}

// init starts the connection health checker goroutine.
func init() {
	go checkActiveConnectionsPeriodically()
}

// WebSocketHandler handles WebSocket connection upgrades and manages the connection lifecycle.
// It validates JWT tokens, upgrades HTTP connects to WebSocket, and starts
// goroutines for reading messages and sending pings. The token can be provided
// either as a query parameter (?token=...) or in the Authorization header.
func WebSocketHandler(w http.ResponseWriter, r *http.Request) {
	playerID, err := extractPlayerID(r)
	if err != nil {
		util.LogError("Error extracting player ID", err)
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		util.LogError("WebSocket upgrade error", err, "player_id", playerID)
		return
	}

	connects.Lock()
	// Close existing connection if player reconnects (and replace)
	if oldConn, exists := connects.m[playerID]; exists && oldConn != nil {
		_ = oldConn.Conn.Close()
	}
	connects.m[playerID] = &SafeConnect{
		Conn: conn,
	}
	connects.Unlock()

	// Cancel any pending disconnect timer if player reconnects
	wasReconnecting := false
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.m[playerID]; exists && timer != nil {
		timer.Stop()
		delete(pendingDisconnects.m, playerID)
		wasReconnecting = true
		util.LogInfo("Player reconnected, cancelled pending disconnect", "player_id", playerID)
	}
	pendingDisconnects.Unlock()

	// Update connected flag in database
	updatePlayerConnected(playerID, true)

	// Configure connection
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	conn.SetReadLimit(maxMessageSize)

	// Check if player has an active game (only non-finished games)
	activeGameID, err := GetActiveGameForPlayer(playerID)
	if err == nil && activeGameID != "" {
		// Verify the game is not finished (double-check)
		gameState, err := db.LoadGame(activeGameID)
		if err != nil {
			util.LogError("Error loading game on reconnect", err, "player_id", playerID, "game_id", activeGameID)
			// Fall through to lobby
		} else if gameState.Finished {
			util.LogWarn("Player tried to reconnect to finished game", "player_id", playerID, "game_id", activeGameID)
			// Game is finished, don't reconnect - clear the game from player's session
			// Remove player from game_players table for this finished game
			if err := db.RemovePlayerFromGame(playerID, activeGameID); err != nil {
				util.LogError("Error removing player from finished game", err, "player_id", playerID, "game_id", activeGameID)
			}
			// Fall through to lobby
		} else {
			// Player has an active non-finished game, send game state immediately
			util.LogInfo("Player reconnected to active game", "player_id", playerID, "game_id", activeGameID, "was_reconnecting", wasReconnecting)
			subscribeForWebSocketEvents(conn, playerID)

			// Ensure game state is initialized in memory
			gs, isNew := ensureGameStateInitialized(activeGameID, gameState)
			if isNew {
				util.LogInfo("Initialized game state on reconnect", "game_id", activeGameID, "pending_attacks", len(gs.pendingAttacks))
			} else if len(gameState.PendingAttacks) > 0 {
				util.LogInfo("Synced pending attacks from database on reconnect", "game_id", activeGameID, "pending_attacks", len(gameState.PendingAttacks))
			}

			// Send new_game event first so client knows which game to display
			// This notifies the frontend that the user has an active game
			notifyNewGame(playerID, activeGameID)
			// Send full game state immediately after reconnect
			// Use a small delay to ensure client WebSocket is fully ready to receive messages
			go func() {
				time.Sleep(100 * time.Millisecond)
				util.LogDebug("Sending game_state to reconnected player", "player_id", playerID, "game_id", activeGameID)
				broadcastGameState(playerID, activeGameID)
			}()
			// Don't add to lobby if they have an active game
			return
		}
	}

	// No active game or game is finished - add to lobby
	if err := db.LobbyUpsert(playerID, false); err != nil {
		util.LogError("Error upserting player to lobby", err, "player_id", playerID)
	} else {
		util.LogInfo("Player joined lobby and set as ready", "player_id", playerID)
	}
	// Broadcast lobby update to all connected players
	broadcastLobby()
	// Try to start a game if enough players are ready
	// Use a goroutine to avoid blocking the connection handler
	go func() {
		// Small delay to ensure both players are fully connected
		time.Sleep(200 * time.Millisecond)
		if gameID, err := lobby.TryStartGame(); err == nil && gameID != "" {
			util.LogInfo("Game started, notifying all players", "game_id", gameID)
			// Game started! Notify all players
			// Load game to get the latest state (with attacker/defender set and pending attacks)
			gameState, err := db.LoadGame(gameID)
			if err != nil {
				util.LogError("Error reloading game", err, "game_id", gameID)
				return
			}
			// Initialize game state (will sync pending attacks from database)
			ensureGameStateInitialized(gameID, gameState)
			// Send new_game event to each player if connected
			sendNewGameEvent(gameState, gameID)
			// Broadcast lobby update after game starts (players removed from lobby)
			broadcastLobby()
		} else if err != nil {
			util.LogError("Error trying to start game", err)
		}
	}()
	// Cleanup on exit
	defer cleanupConnection(playerID)
	// Subscribe for events
	subscribeForWebSocketEvents(conn, playerID)
}

func subscribeForWebSocketEvents(conn *websocket.Conn, playerID string) {
	// Start ping ticker
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	// Start reader goroutine
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Use the raw connection for reading (reading is safe without mutex as it's single-threaded per connection)
		// The SafeConnect mutex is only needed for writes which can happen concurrently
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					util.LogError("WebSocket read error", err, "player_id", playerID)
				}
				return
			}

			var m WebSocketMessage
			if err := json.Unmarshal(msg, &m); err != nil {
				util.LogError("Error unmarshaling message", err, "player_id", playerID)
				continue
			}

			t, _ := m["type"].(string)
			if t == "" {
				util.LogWarn("Received message without type", "player_id", playerID, "message", m)
				continue
			}
			util.LogDebug("Received message", "player_id", playerID, "message_type", t)
			switch t {
			case "set_ready":
				// This is still supported for backward compatibility, but players are auto-ready when they connect
				ready, _ := m["ready"].(bool)
				handleSetReady(playerID, ready)
			case "play_card":
				handlePlayCardDurak(playerID, m)
			case "end_turn":
				util.LogDebug("Handling end_turn", "player_id", playerID)
				handleEndTurn(playerID)
			case "get_game_state":
				gameID, _ := m["game_id"].(string)
				if gameID != "" {
					if err := util.ValidateGameID(gameID); err != nil {
						sendErrorToPlayer(playerID, err.Error())
						continue
					}
				}
				handleGetGameState(playerID, gameID)
			case "give_up":
				handleGiveUp(playerID)
			case "pickup":
				handlePickup(playerID)
			case "leave_lobby":
				handleLeaveLobby(playerID)
			case "get_user_info":
				handleGetUserInfo(playerID)
			case "get_active_game":
				handleGetActiveGame(playerID)
			default:
				util.LogWarn("Unknown message type", "player_id", playerID, "message_type", t, "message", m)
			}
		}
	}()

	// Handle ping/pong and connection closure
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			connects.Lock()
			c := connects.m[playerID]
			connects.Unlock()
			if c == nil {
				return
			}

			c.Mu.Lock()
			if err := c.Conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(writeWait)); err != nil {
				util.LogError("Error sending ping", err, "player_id", playerID)
				c.Mu.Unlock()
				return
			}
			c.Mu.Unlock()
		}
	}
}

func handleSetReady(playerID string, ready bool) {
	if err := db.LobbyUpsert(playerID, ready); err != nil {
		util.LogError("Error updating lobby status", err, "player_id", playerID, "ready", ready)
	}
	broadcastLobby()
	// Try to start game if enough players are ready
	// Use a goroutine to avoid blocking message handling
	go func() {
		// Small delay to ensure both players are fully connected
		time.Sleep(200 * time.Millisecond)
		if gameID, err := lobby.TryStartGame(); err == nil && gameID != "" {
			util.LogInfo("Game started from set_ready", "game_id", gameID)
			// Load game to get the latest state (with attacker/defender set)
			gameState, err := db.LoadGame(gameID)
			if err != nil {
				util.LogError("Error reloading game", err, "game_id", gameID)
				return
			}
			// Initialize game state (will sync pending attacks from database)
			ensureGameStateInitialized(gameID, gameState)

			// send new_game event to each player if connected
			sendNewGameEvent(gameState, gameID)
			// Broadcast lobby update after game starts (players removed from lobby)
			broadcastLobby()
		}
	}()
}

func handleGetGameState(playerID string, gameID string) {
	if gameID != "" {
		gameState, err := db.LoadGame(gameID)
		if err != nil {
			sendErrorToPlayer(playerID, "Game not found")
		}
		// Check if game is finished - don't allow reconnection to finished games
		if gameState != nil && gameState.Finished {
			sendErrorToPlayer(playerID, "Cannot reconnect to finished game")
			util.LogWarn("Player tried to get state for finished game", "player_id", playerID, "game_id", gameID)
			// Remove player from game_players table for this finished game
			if err := db.RemovePlayerFromGame(playerID, gameID); err != nil {
				util.LogError("Error removing player from finished game", err, "player_id", playerID, "game_id", gameID)
			}
		}
		// Ensure game state is initialized before sending
		_, isNew := ensureGameStateInitialized(gameID, gameState)
		if isNew {
			util.LogInfo("Initialized game state on get_game_state request", "game_id", gameID, "pending_attacks", len(gameState.PendingAttacks))
		}
		broadcastGameState(playerID, gameID)
	}
}

// Send new_game event to each player if connected
func sendNewGameEvent(gameState *db.GameModel, gameID string) {
	for _, p := range gameState.Players {
		// Check if player is connected before sending
		connects.Lock()
		conn := connects.m[p.ID]
		connects.Unlock()

		if conn != nil {
			util.LogDebug("Notifying player about new game", "player_id", p.ID, "game_id", gameID)
			notifyNewGame(p.ID, gameID)
			// Small delay between messages to avoid overwhelming the connection
			time.Sleep(100 * time.Millisecond)
			// Send initial game state
			broadcastGameState(p.ID, gameID)
		} else {
			util.LogDebug("Player not connected, skipping notification", "player_id", p.ID, "game_id", gameID)
		}
	}
}

// updatePlayerConnected updates the connected status of a player in the database.
func updatePlayerConnected(playerID string, connected bool) {
	if err := db.UpdatePlayerConnected(playerID, connected); err != nil {
		util.LogError("Error updating connected flag", err, "player_id", playerID, "connected", connected)
	}
}

// removePlayerFromLobby removes a player from the lobby and marks them as disconnected.
// This is called after the reconnection grace period expires.
func removePlayerFromLobby(playerID string) {
	// Update connected flag to false
	updatePlayerConnected(playerID, false)

	// Remove from lobby
	if err := db.LobbyRemove(playerID); err != nil {
		util.LogError("Error removing player from lobby", err, "player_id", playerID)
	}

	// Broadcast lobby update to all remaining connected players
	broadcastLobby()

	util.LogInfo("Player removed from lobby after disconnect timeout", "player_id", playerID)
}

// cleanupConnection handles cleanup when a WebSocket connection is lost.
// It starts a grace period timer (ReconnectGracePeriod) before removing the player
// from the lobby and marking them as disconnected, allowing time for reconnection.
func cleanupConnection(playerID string) {
	connects.Lock()
	connExists := false
	var connToClose *SafeConnect
	if conn, exists := connects.m[playerID]; exists {
		connExists = true
		connToClose = conn
		delete(connects.m, playerID)
	}
	connects.Unlock()
	// Close connection with mutex protection to avoid race with writes
	if connToClose != nil {
		connToClose.Mu.Lock()
		_ = connToClose.Conn.Close()
		connToClose.Mu.Unlock()
	}
	// Only schedule removal if connection existed
	if connExists {
		// Check for existing timer and cancel it before creating new one
		pendingDisconnects.Lock()
		if existingTimer, exists := pendingDisconnects.m[playerID]; exists {
			existingTimer.Stop()
			util.LogDebug("Cancelled existing disconnect timer", "player_id", playerID)
		}
		pendingDisconnects.Unlock()
		// Create a timer to remove player after ReconnectGracePeriod
		timer := time.AfterFunc(ReconnectGracePeriod, func() {
			// Check if player reconnected
			connects.Lock()
			_, stillConnected := connects.m[playerID]
			connects.Unlock()

			if !stillConnected {
				// Player didn't reconnect, remove from lobby
				removePlayerFromLobby(playerID)
			}
			// Clean up timer entry
			pendingDisconnects.Lock()
			delete(pendingDisconnects.m, playerID)
			pendingDisconnects.Unlock()
		})
		pendingDisconnects.Lock()
		pendingDisconnects.m[playerID] = timer
		pendingDisconnects.Unlock()
		util.LogInfo("Player disconnected, grace period started", "player_id", playerID, "grace_period", ReconnectGracePeriod)
	}
}

// notifyNewGame sends a new_game event to a player when they join a game.
func notifyNewGame(playerID, gameID string) {
	connects.Lock()
	c := connects.m[playerID]
	connects.Unlock()
	if c == nil {
		return
	}

	ev := map[string]interface{}{"type": "new_game", "game_id": gameID}
	b, err := json.Marshal(ev)
	if err != nil {
		util.LogError("Error marshaling new_game event", err, "player_id", playerID, "game_id", gameID)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogError("Error writing new_game message", err, "player_id", playerID, "game_id", gameID)
		cleanupConnection(playerID)
	}
}

// broadcastLobby sends the current lobby state to all connected players.
// It fetches lobby entries from the database, enriches them with user information,
// and sends a lobby_update message to all connected WebSocket clients.
func broadcastLobby() {
	players, _ := GetLobbyPlayers()

	ev := map[string]interface{}{"type": "lobby_update", "lobby_players": players}
	b, err := json.Marshal(ev)
	if err != nil {
		util.LogError("Error marshaling lobby_update", err)
		return
	}

	connects.Lock()
	// Create a copy of SafeConnect references to avoid holding lock during writes
	connectsCopy := make(map[string]*SafeConnect, len(connects.m))
	for k, v := range connects.m {
		connectsCopy[k] = v
	}
	connects.Unlock()

	// Send to all connects with proper mutex protection
	for pid, c := range connectsCopy {
		if c == nil {
			continue
		}
		c.Mu.Lock()
		_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
		err := c.Conn.WriteMessage(websocket.TextMessage, b)
		c.Mu.Unlock()
		if err != nil {
			util.LogError("Error writing lobby_update", err, "player_id", pid)
			// Cleanup will handle the disconnect with grace period
			go cleanupConnection(pid)
		}
	}
}

// GetLobbyPlayers retrieves all players currently in the lobby with their usernames and statistics.
// Returns a slice of maps containing player information (id, username, ready, wins, losses).
func GetLobbyPlayers() ([]map[string]interface{}, error) {
	entries, err := db.LobbyList()
	if err != nil {
		return nil, err
	}
	var players []map[string]interface{}
	for _, e := range entries {
		// Get username and stats for this player
		username := getUsernameForPlayerID(e.PlayerID)
		wins := 0
		losses := 0

		userID, err := auth.GetUserIDFromPlayerID(db.GetConn(), e.PlayerID)
		if err == nil {
			user, err := auth.GetUserByID(db.GetConn(), userID)
			if err == nil {
				wins = user.Wins
				losses = user.Losses
			}
		}

		players = append(players, map[string]interface{}{
			"id":       e.PlayerID,
			"username": username,
			"ready":    e.Ready,
			"wins":     wins,
			"losses":   losses,
		})
	}
	return players, nil
}

// GetActiveGameForPlayer finds an active (non-finished) game for a given player.
// Returns the game ID if found, empty string if no active game exists.
// This is a wrapper around db.GetActiveGameForPlayer for backward compatibility.
func GetActiveGameForPlayer(playerID string) (string, error) {
	return db.GetActiveGameForPlayer(playerID)
}

func findPlayerInGame(gm *db.GameModel, playerID string) *db.PlayerModel {
	for _, p := range gm.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

// handleGiveUp processes a player's surrender action.
// It ends the game, assigns a loss to the surrendering player and a win to the opponent(s),
// updates statistics, and broadcasts the final game state.
func handleGiveUp(playerID string) {
	// Verify player is still connected
	connects.Lock()
	c := connects.m[playerID]
	connects.Unlock()

	if c == nil {
		util.LogWarn("Player not connected in handleGiveUp", "player_id", playerID)
		return
	}

	// Find active game
	gameState, gameID := findPlayerGame(playerID)
	if gameState == nil || gameID == "" {
		util.LogWarn("Player not in any active game", "player_id", playerID)
		sendErrorToPlayer(playerID, "No active game found")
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
		sendErrorToPlayer(playerID, "Game is already finished")
		return
	}

	// Find player in game
	givingUpPlayer := findPlayerInGame(gameState, playerID)
	if givingUpPlayer == nil {
		util.LogWarn("Player not found in game", "player_id", playerID, "game_id", gameID)
		sendErrorToPlayer(playerID, "Player not found in game")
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
	if err := db.SaveGame(gameState); err != nil {
		util.LogError("Error saving game after give up", err, "game_id", gameID, "player_id", playerID)
		sendErrorToPlayer(playerID, "Error processing give up")
		return
	}

	// Update statistics
	updatePlayerStatistics(gameState, loserID)
	util.LogInfo("Updated statistics after give up", "loser_id", loserID, "game_id", gameID)

	// Broadcast to all players with delay to ensure message delivery
	for _, p := range gameState.Players {
		// Small delay between broadcasts
		time.Sleep(50 * time.Millisecond)
		broadcastGameState(p.ID, gameID)
		util.LogDebug("Broadcasting final state", "game_id", gameID, "player_id", p.ID)
	}
	// Broadcast lobby update to all remaining connected players
	broadcastLobby()

	util.LogInfo("Give up processed", "player_id", playerID, "game_id", gameID)
}

// handleLeaveLobby removes player from lobby immediately
func handleLeaveLobby(playerID string) {
	// Cancel any pending disconnect timer since user explicitly left
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.m[playerID]; exists && timer != nil {
		timer.Stop()
		delete(pendingDisconnects.m, playerID)
		util.LogDebug("Cancelled pending disconnect timer", "player_id", playerID)
	}
	pendingDisconnects.Unlock()

	// Remove from lobby immediately
	if err := db.LobbyRemove(playerID); err != nil {
		util.LogError("Error removing player from lobby", err, "player_id", playerID)
	} else {
		util.LogInfo("Player left lobby", "player_id", playerID)
	}

	// Update connected flag to false
	updatePlayerConnected(playerID, false)

	// Broadcast lobby update to all remaining players
	broadcastLobby()
}

// broadcastGameState sends the current game state to a specific player.
// It loads the game from the database and sends all relevant information including
// players, scores, current round, table cards, and the player's hand.
func broadcastGameState(playerID, gameID string) {
	gameState, err := db.LoadGame(gameID)
	if err != nil {
		util.LogError("Error loading game for broadcast", err, "player_id", playerID, "game_id", gameID)
		return
	}

	// Get current player's hand
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		return
	}

	// Get table cards for current round (attack/defend pairs) and pending attacks
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	tableCards := make(map[string]string)
	pendingAttacks := make([]string, 0)
	if !exists || gs == nil {
		// Initialize game state if it doesn't exist (e.g., after server restart or reconnect)
		// Load pending attacks from database
		pendingAttacksFromDB := make([]string, len(gameState.PendingAttacks))
		copy(pendingAttacksFromDB, gameState.PendingAttacks)

		gs = &GameState{
			attackCards:    make(map[string]string),
			pendingAttacks: pendingAttacksFromDB,
			round:          gameState.CurrentRound,
		}
		gameStates.m[gameID] = gs
		util.LogInfo("Initialized game state (reconnect scenario)", "game_id", gameID, "pending_attacks", len(pendingAttacksFromDB))
	} else {
		// Game state exists - sync pending attacks from database to ensure consistency
		// This is important for reconnection scenarios
		gs.Lock()
		// Always sync pending attacks from database to ensure we have the latest state
		if len(gameState.PendingAttacks) > 0 {
			gs.pendingAttacks = make([]string, len(gameState.PendingAttacks))
			copy(gs.pendingAttacks, gameState.PendingAttacks)
			util.LogDebug("Synced pending attacks from database", "game_id", gameID, "pending_attacks", len(gameState.PendingAttacks))
		} else if len(gs.pendingAttacks) > 0 {
			// Memory has pending attacks but database doesn't - this shouldn't happen, but sync to DB
			gameState.PendingAttacks = make([]string, len(gs.pendingAttacks))
			copy(gameState.PendingAttacks, gs.pendingAttacks)
		}
		gs.Unlock()
	}
	gs.Lock()
	for attackCard, defendCard := range gs.attackCards {
		tableCards[attackCard] = defendCard
	}
	// Use pending attacks from in-memory state (which may have been synced from DB)
	pendingAttacks = append(pendingAttacks, gs.pendingAttacks...)
	gs.Unlock()
	gameStates.Unlock()

	// Build scores
	scores := make(map[string]int)
	for _, p := range gameState.Players {
		scores[p.ID] = p.Score
	}

	// Build players list with usernames
	players := make([]map[string]interface{}, 0, len(gameState.Players))
	for _, p := range gameState.Players {
		username := getUsernameForPlayerID(p.ID)
		players = append(players, map[string]interface{}{
			"id":       p.ID,
			"username": username,
			"score":    p.Score,
		})
	}

	ev := map[string]interface{}{
		"type":            "game_state",
		"game_id":         gameID,
		"hand":            player.Hand,
		"round":           gameState.CurrentRound,
		"current_player":  gameState.CurrentPlayerID,
		"attacker_id":     gameState.AttackerID,
		"defender_id":     gameState.DefenderID,
		"phase":           gameState.Phase,
		"trump_suit":      gameState.TrumpSuit,
		"deck_size":       len(gameState.Deck),
		"table_cards":     tableCards,
		"pending_attacks": pendingAttacks,
		"scores":          scores,
		"players":         players,
		"finished":        gameState.Finished,
		"winner":          gameState.WinnerID,
	}

	sendToPlayer(playerID, ev)
}

// handleGetUserInfo sends the current user's information via WebSocket.
func handleGetUserInfo(playerID string) {
	user, err := auth.GetUserByID(db.GetConn(), playerID)
	if err != nil {
		sendErrorToPlayer(playerID, "User not found")
		return
	}

	sendToPlayer(playerID, map[string]interface{}{
		"type": "user_info",
		"data": map[string]interface{}{
			"user_id":  user.ID,
			"username": user.Username,
			"email":    user.Email,
			"wins":     user.Wins,
			"losses":   user.Losses,
		},
	})
}

// handleGetActiveGame sends the active game ID for the current player via WebSocket.
func handleGetActiveGame(playerID string) {
	gameID, err := GetActiveGameForPlayer(playerID)
	if err != nil {
		sendErrorToPlayer(playerID, err.Error())
		return
	}

	sendToPlayer(playerID, map[string]interface{}{
		"type": "active_game",
		"data": map[string]interface{}{
			"game_id": gameID,
		},
	})
}
