// Package ws handles WebSocket connects for real-time game communication.
// It manages player connects, game state synchronization, lobby updates,
// and all game actions (playing cards, giving up, etc.).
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
	"github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/lobby"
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

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true },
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
	// Try to get JWT token from query or header
	tokenString := r.URL.Query().Get("token")
	if tokenString == "" {
		authHeader := r.Header.Get("Authorization")
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			tokenString = authHeader[7:]
		}
	}

	var playerID string

	// If token provided, validate it
	if tokenString != "" {
		claims, err := auth.ValidateToken(tokenString)
		if err != nil {
			log.Printf("Invalid JWT token: %v", err)
			http.Error(w, "Invalid token", http.StatusUnauthorized)
			return
		}
		playerID = claims.UserID
		log.Printf("WebSocket connection authenticated for user: %s", claims.Username)
	} else {
		// Fallback to player_id query param for backward compatibility
		playerID = r.URL.Query().Get("player_id")
		if playerID == "" {
			playerID = r.RemoteAddr
		}
		log.Printf("WebSocket connection using player_id: %s", playerID)
	}

	// Validate playerID is not empty
	if playerID == "" {
		log.Println("Invalid player ID")
		http.Error(w, "Invalid player ID", http.StatusBadRequest)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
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
		log.Printf("Player %s reconnected, cancelled pending disconnect", playerID)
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
			log.Printf("Error loading game %s on reconnect: %v", activeGameID, err)
			// Fall through to lobby
		} else if gameState.Finished {
			log.Printf("Player %s tried to reconnect to finished game %s, ignoring and clearing from session", playerID, activeGameID)
			// Game is finished, don't reconnect - clear the game from player's session
			// Remove player from game_players table for this finished game
			if _, err := db.Conn.Exec(`DELETE FROM game_players WHERE player_id = $1 AND game_id = $2`, playerID, activeGameID); err != nil {
				log.Printf("Error removing player %s from finished game %s: %v", playerID, activeGameID, err)
			}
			// Fall through to lobby
		} else {
			// Player has an active non-finished game, send game state immediately
			log.Printf("Player %s reconnected to active game %s (wasReconnecting: %v)", playerID, activeGameID, wasReconnecting)
			subscribeForWebSocketEvents(conn, playerID)

			// Ensure game state is initialized in memory
			gameStates.Lock()
			gs, exists := gameStates.m[activeGameID]
			if !exists {
				// Load pending attacks from database
				pendingAttacksFromDB := make([]string, len(gameState.PendingAttacks))
				copy(pendingAttacksFromDB, gameState.PendingAttacks)
				gs = &GameState{
					attackCards:    make(map[string]string),
					pendingAttacks: pendingAttacksFromDB,
					round:          gameState.CurrentRound,
				}
				gameStates.m[activeGameID] = gs
				log.Printf("Initialized game state for game %s on reconnect with %d pending attacks", activeGameID, len(pendingAttacksFromDB))
			} else {
				// Game state exists - sync pending attacks from database to ensure consistency
				gs.Lock()
				if len(gameState.PendingAttacks) > 0 {
					// Sync pending attacks from database
					gs.pendingAttacks = make([]string, len(gameState.PendingAttacks))
					copy(gs.pendingAttacks, gameState.PendingAttacks)
					log.Printf("Synced %d pending attacks from database for game %s on reconnect", len(gameState.PendingAttacks), activeGameID)
				}
				gs.Unlock()
			}
			gameStates.Unlock()

			// Send new_game event first so client knows which game to display
			// This notifies the frontend that the user has an active game
			notifyNewGame(playerID, activeGameID)
			// Send full game state immediately after reconnect
			// Use a small delay to ensure client WebSocket is fully ready to receive messages
			go func() {
				time.Sleep(100 * time.Millisecond)
				log.Printf("Sending game_state to reconnected player %s for game %s", playerID, activeGameID)
				broadcastGameState(playerID, activeGameID)
			}()
			// Don't add to lobby if they have an active game
			return
		}
	}

	// No active game or game is finished - add to lobby
	// Put player in lobby and automatically set as ready (searching for game)
	if err := db.LobbyUpsert(playerID, true); err != nil {
		log.Printf("Error upserting player to lobby: %v", err)
	} else {
		log.Printf("Player %s joined lobby and set as ready", playerID)
	}
	// Broadcast lobby update to all connected players
	broadcastLobby()
	// Try to start a game if enough players are ready
	// Use a goroutine to avoid blocking the connection handler
	go func() {
		// Small delay to ensure both players are fully connected
		time.Sleep(200 * time.Millisecond)
		if gameID, err := lobby.TryStartGame(); err == nil && gameID != "" {
			log.Printf("Game %s started! Notifying all players...", gameID)
			// Game started! Notify all players
			// Initialize game state
			gameStates.Lock()
			gameStates.m[gameID] = &GameState{
				attackCards:    make(map[string]string),
				pendingAttacks: make([]string, 0),
				round:          0,
			}
			gameStates.Unlock()

			// Load game to get the latest state (with attacker/defender set and pending attacks)
			gameState, err := db.LoadGame(gameID)
			if err != nil {
				log.Printf("Error reloading game: %v", err)
				return
			}
			// Update pending attacks in game state from database
			gameStates.Lock()
			if gs, exists := gameStates.m[gameID]; exists {
				gs.Lock()
				gs.pendingAttacks = make([]string, len(gameState.PendingAttacks))
				copy(gs.pendingAttacks, gameState.PendingAttacks)
				gs.Unlock()
			}
			gameStates.Unlock()

			// Send new_game event to each player if connected
			sendNewGameEvent(gameState, gameID)

			// Broadcast lobby update after game starts (players removed from lobby)
			broadcastLobby()
		} else if err != nil {
			log.Printf("Error trying to start game: %v", err)
		}
	}()

	// Cleanup on exit
	defer cleanupConnection(playerID)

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
					log.Printf("WebSocket read error for player %s: %v", playerID, err)
				}
				return
			}

			var m WebSocketMessage
			if err := json.Unmarshal(msg, &m); err != nil {
				log.Printf("Error unmarshaling message: %v", err)
				continue
			}

			t, _ := m["type"].(string)
			if t == "" {
				log.Printf("Received message without type from player %s: %v", playerID, m)
				continue
			}
			log.Printf("Received message type '%s' from player %s", t, playerID)
			switch t {
			case "set_ready":
				// This is still supported for backward compatibility, but players are auto-ready when they connect
				ready, _ := m["ready"].(bool)
				if err := db.LobbyUpsert(playerID, ready); err != nil {
					log.Printf("Error updating lobby status: %v", err)
					continue
				}
				broadcastLobby()
				// Try to start game if enough players are ready
				// Use a goroutine to avoid blocking message handling
				go func() {
					// Small delay to ensure both players are fully connected
					time.Sleep(200 * time.Millisecond)
					if gameID, err := lobby.TryStartGame(); err == nil && gameID != "" {
						log.Printf("Game %s started from set_ready! Notifying all players...", gameID)
						// Initialize game state
						gameStates.Lock()
						gameStates.m[gameID] = &GameState{
							attackCards:    make(map[string]string),
							pendingAttacks: make([]string, 0),
							round:          0,
						}
						gameStates.Unlock()

						// Load game to get the latest state (with attacker/defender set)
						gameState, err := db.LoadGame(gameID)
						if err != nil {
							log.Printf("Error reloading game: %v", err)
							return
						}

						// send new_game event to each player if connected
						sendNewGameEvent(gameState, gameID)
						// Broadcast lobby update after game starts (players removed from lobby)
						broadcastLobby()
					}
				}()
			case "play_card":
				handlePlayCardDurak(playerID, m)
			case "end_turn":
				log.Printf("Handling end_turn for player %s", playerID)
				handleEndTurn(playerID)
			case "get_game_state":
				gameID, _ := m["game_id"].(string)
				if gameID != "" {
					// Check if game is finished - don't allow reconnection to finished games
					gameState, err := db.LoadGame(gameID)
					if err != nil {
						sendErrorToPlayer(playerID, "Game not found")
						continue
					}

					if gameState.Finished {
						sendErrorToPlayer(playerID, "Cannot reconnect to finished game")
						log.Printf("Player %s tried to get state for finished game %s", playerID, gameID)
						// Remove player from game_players table for this finished game
						if _, err = db.Conn.Exec(`DELETE FROM game_players WHERE player_id = $1 AND game_id = $2`, playerID, gameID); err != nil {
							log.Printf("Error removing player %s from finished game %s: %v", playerID, gameID, err)
						}
						continue
					}

					// Ensure game state is initialized before sending
					gameStates.Lock()
					_, exists := gameStates.m[gameID]
					if !exists {
						// Load pending attacks from database
						pendingAttacksFromDB := make([]string, len(gameState.PendingAttacks))
						copy(pendingAttacksFromDB, gameState.PendingAttacks)
						gameStates.m[gameID] = &GameState{
							attackCards:    make(map[string]string),
							pendingAttacks: pendingAttacksFromDB,
							round:          gameState.CurrentRound,
						}
						log.Printf("Initialized game state for game %s on get_game_state request with %d pending attacks", gameID, len(pendingAttacksFromDB))
					}
					gameStates.Unlock()
					broadcastGameState(playerID, gameID)
				}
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
				log.Printf("Unknown message type '%s' from player %s: %v", t, playerID, m)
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
				log.Printf("Error sending ping to player %s: %v", playerID, err)
				c.Mu.Unlock()
				return
			}
			c.Mu.Unlock()
		}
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
			log.Printf("Notifying player %s about new game %s", p.ID, gameID)
			notifyNewGame(p.ID, gameID)
			// Small delay between messages to avoid overwhelming the connection
			time.Sleep(100 * time.Millisecond)
			// Send initial game state
			broadcastGameState(p.ID, gameID)
		} else {
			log.Printf("Player %s not connected, skipping notification", p.ID)
		}
	}
}

// updatePlayerConnected updates the connected status of a player in the database.
func updatePlayerConnected(playerID string, connected bool) {
	_, err := db.Conn.Exec(`
		UPDATE players 
		SET connected = $1, updated_at = now()
		WHERE id = $2
	`, connected, playerID)
	if err != nil {
		log.Printf("Error updating connected flag for player %s: %v", playerID, err)
	}
}

// removePlayerFromLobby removes a player from the lobby and marks them as disconnected.
// This is called after the reconnection grace period expires.
func removePlayerFromLobby(playerID string) {
	// Update connected flag to false
	updatePlayerConnected(playerID, false)

	// Remove from lobby
	if err := db.LobbyRemove(playerID); err != nil {
		log.Printf("Error removing player %s from lobby: %v", playerID, err)
	}

	// Broadcast lobby update to all remaining connected players
	broadcastLobby()

	log.Printf("Player %s removed from lobby after disconnect timeout", playerID)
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
			log.Printf("Cancelled existing disconnect timer for player %s before creating new one", playerID)
		}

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

		pendingDisconnects.m[playerID] = timer
		pendingDisconnects.Unlock()

		log.Printf("Player %s disconnected, will be removed from lobby in %s if not reconnected", playerID, ReconnectGracePeriod)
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
		log.Printf("Error marshaling new_game event: %v", err)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		log.Printf("Error writing new_game message to %s: %v", playerID, err)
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
		log.Printf("Error marshaling lobby_update: %v", err)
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
			log.Printf("Error writing lobby_update to %s: %v", pid, err)
			// Cleanup will handle the disconnect with grace period
			go cleanupConnection(pid)
		}
	}
}

// CreateNewGameForPlayer creates a new game for a player or adds them to the lobby.
// If there are enough ready players in the lobby, it starts a multiplayer game.
// Otherwise, it creates a single-player game for the requesting player.
// Returns the game ID or an error if game creation fails.
func CreateNewGameForPlayer(playerID string) (string, error) {
	// Ensure player exists in database
	if err := db.LobbyUpsert(playerID, true); err != nil {
		return "", fmt.Errorf("failed to add player to lobby: %w", err)
	}

	// Try to start a game with ready players from database
	gameID, err := lobby.TryStartGame()
	if err != nil {
		return "", fmt.Errorf("failed to start game: %w", err)
	}

	if gameID != "" {
		// Game started with multiple players
		// Initialize game state
		gameState, err := db.LoadGame(gameID)
		if err != nil {
			return "", fmt.Errorf("failed to load game: %w", err)
		}

		gameStates.Lock()
		gameStates.m[gameID] = &GameState{
			attackCards:    make(map[string]string),
			pendingAttacks: make([]string, 0),
			round:          0,
		}
		// Set first player as current
		if len(gameState.Players) > 0 {
			gameState.CurrentPlayerID = gameState.Players[0].ID
			gameState.CurrentRound = 0
			if err := db.SaveGame(gameState); err != nil {
				gameStates.Unlock()
				return "", fmt.Errorf("failed to save game: %w", err)
			}
		}
		gameStates.Unlock()

		return gameID, nil
	}

	// No game could be started (not enough ready players)
	// Create a single-player game for this player
	gameID = fmt.Sprintf("game_%d", time.Now().UnixNano())
	deck := game.GenerateDeck()

	// Select trump suit (use first card, then remove it from deck)
	trumpSuit, deck := game.SelectTrumpSuit(deck)

	gameState := &db.GameModel{
		ID:             gameID,
		CurrentRound:   0,
		TrumpSuit:      trumpSuit,
		Phase:          "attack",
		Deck:           []string{}, // Will be set after dealing initial cards
		DiscardedCards: []string{}, // Initialize empty discarded cards
	}

	p := &db.PlayerModel{
		ID:        playerID,
		Hand:      make([]string, 0, 5),
		Connected: true,
	}

	// Deal initial 5 cards to player
	deckIndex := 0
	for i := 0; i < 5 && deckIndex < len(deck); i++ {
		p.Hand = append(p.Hand, deck[deckIndex])
		deckIndex++
	}

	// Store remaining cards in the deck
	gameState.Deck = deck[deckIndex:]
	gameState.Players = append(gameState.Players, p)
	gameState.CurrentPlayerID = playerID
	gameState.AttackerID = playerID

	if err := db.SaveGame(gameState); err != nil {
		return "", fmt.Errorf("failed to save game: %w", err)
	}

	// Initialize game state
	gameStates.Lock()
	gameStates.m[gameID] = &GameState{
		attackCards:    make(map[string]string),
		pendingAttacks: make([]string, 0),
		round:          0,
	}
	gameStates.Unlock()

	return gameID, nil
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
		username := e.PlayerID // Default to player ID if username not found
		wins := 0
		losses := 0

		userID, err := auth.GetUserIDFromPlayerID(db.Conn, e.PlayerID)
		if err == nil {
			user, err := auth.GetUserByID(db.Conn, userID)
			if err == nil {
				username = user.Username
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

// sendErrorToPlayer sends an error message to a specific player via WebSocket.
func sendErrorToPlayer(playerID string, message string) {
	sendToPlayer(playerID, map[string]interface{}{
		"type":    "error",
		"message": message,
	})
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

// GetActiveGameForPlayer finds an active (non-finished) game for a given player.
// Returns the game ID if found, empty string if no active game exists.
func GetActiveGameForPlayer(playerID string) (string, error) {
	// Query database to find active game for player
	rows, err := db.Conn.Query(`
		SELECT game_id FROM game_players 
		WHERE player_id = $1 
		AND game_id IN (SELECT id FROM games WHERE finished = false)
		LIMIT 1
	`, playerID)
	if err != nil {
		return "", fmt.Errorf("error finding player game: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		return "", nil // No active game
	}

	var gameID string
	if err := rows.Scan(&gameID); err != nil {
		return "", fmt.Errorf("error scanning game ID: %w", err)
	}

	return gameID, nil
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
		log.Printf("handleGiveUp: Player %s is not connected", playerID)
		return
	}

	// Find active game
	gameState, gameID := findPlayerGame(playerID)
	if gameState == nil || gameID == "" {
		log.Printf("handleGiveUp: Player %s not in any active game", playerID)
		sendErrorToPlayer(playerID, "No active game found")
		return
	}
	log.Printf("handleGiveUp: Found game %s for player %s", gameID, playerID)

	// Ensure game state exists
	gameStates.Lock()
	_, exists := gameStates.m[gameID]
	if !exists {
		pendingAttacksFromDB := make([]string, len(gameState.PendingAttacks))
		copy(pendingAttacksFromDB, gameState.PendingAttacks)
		gameStates.m[gameID] = &GameState{
			attackCards:    make(map[string]string),
			pendingAttacks: pendingAttacksFromDB,
			round:          gameState.CurrentRound,
		}
		log.Printf("Initialized game state for game %s in handleGiveUp", gameID)
	}
	gameStates.Unlock()

	// Check if already finished
	if gameState.Finished {
		log.Printf("handleGiveUp: Game %s is already finished", gameID)
		sendErrorToPlayer(playerID, "Game is already finished")
		return
	}

	// Find player in game
	givingUpPlayer := findPlayerInGame(gameState, playerID)
	if givingUpPlayer == nil {
		log.Printf("handleGiveUp: Player %s not found in game %s", playerID, gameID)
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
	gameState.Phase = "finished"

	// Clear game state
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	if exists && gs != nil {
		gs.attackCards = make(map[string]string)
		gs.pendingAttacks = make([]string, 0)
	}
	gameState.PendingAttacks = make([]string, 0)
	gameStates.Unlock()

	// Save game
	if err := db.SaveGame(gameState); err != nil {
		log.Printf("Error saving game after give up: %v", err)
		sendErrorToPlayer(playerID, "Error processing give up")
		return
	}

	// Update statistics
	for _, p := range gameState.Players {
		userID, err := auth.GetUserIDFromPlayerID(db.Conn, p.ID)
		if err != nil {
			log.Printf("Error getting user ID for player %s: %v", p.ID, err)
			continue
		}
		if p.ID == loserID {
			err := auth.IncrementLoss(db.Conn, userID)
			if err != nil {
				log.Printf("Player %s decrement win error: %v", userID, err)
			}
			log.Printf("Player %s lost (gave up)", p.ID)
		} else {
			err := auth.IncrementWin(db.Conn, userID)
			if err != nil {
				log.Printf("Player %s increment win error: %v", userID, err)
			}
			log.Printf("Player %s won (opponent gave up)", p.ID)
		}
	}

	// Broadcast to all players with delay to ensure message delivery
	for _, p := range gameState.Players {
		// Small delay between broadcasts
		time.Sleep(50 * time.Millisecond)
		broadcastGameState(p.ID, gameID)
		log.Printf("Broadcasting final state for game: %s, player: %v", gameID, p.ID)
	}

	log.Printf("Give up processed: Player %s gave up in game %s", playerID, gameID)
}

// handleLeaveLobby removes player from lobby immediately
func handleLeaveLobby(playerID string) {
	// Cancel any pending disconnect timer since user explicitly left
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.m[playerID]; exists && timer != nil {
		timer.Stop()
		delete(pendingDisconnects.m, playerID)
		log.Printf("Cancelled pending disconnect timer for player %s", playerID)
	}
	pendingDisconnects.Unlock()

	// Remove from lobby immediately
	if err := db.LobbyRemove(playerID); err != nil {
		log.Printf("Error removing player %s from lobby: %v", playerID, err)
	} else {
		log.Printf("Player %s left lobby", playerID)
	}

	// Update connected flag to false
	updatePlayerConnected(playerID, false)

	// Broadcast lobby update to all remaining players
	broadcastLobby()
}

func findPlayerIndex(gm *db.GameModel, playerID string) int {
	for i, p := range gm.Players {
		if p.ID == playerID {
			return i
		}
	}
	return -1
}

// broadcastGameState sends the current game state to a specific player.
// It loads the game from the database and sends all relevant information including
// players, scores, current round, table cards, and the player's hand.
func broadcastGameState(playerID, gameID string) {
	gameState, err := db.LoadGame(gameID)
	if err != nil {
		log.Printf("Error loading game for broadcast: %v", err)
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
		log.Printf("Initialized game state for game %s (reconnect scenario) with %d pending attacks", gameID, len(pendingAttacksFromDB))
	} else {
		// Game state exists - sync pending attacks from database to ensure consistency
		// This is important for reconnection scenarios
		gs.Lock()
		// Always sync pending attacks from database to ensure we have the latest state
		if len(gameState.PendingAttacks) > 0 {
			gs.pendingAttacks = make([]string, len(gameState.PendingAttacks))
			copy(gs.pendingAttacks, gameState.PendingAttacks)
			log.Printf("Synced %d pending attacks from database for game %s", len(gameState.PendingAttacks), gameID)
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
		// Get username for this player
		username := p.ID // Default to player ID if username not found
		userID, err := auth.GetUserIDFromPlayerID(db.Conn, p.ID)
		if err == nil {
			user, err := auth.GetUserByID(db.Conn, userID)
			if err == nil {
				username = user.Username
			}
		}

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

// handleGetUserInfo sends the current user's information via WebSocket.
func handleGetUserInfo(playerID string) {
	user, err := auth.GetUserByID(db.Conn, playerID)
	if err != nil {
		sendErrorToPlayer(playerID, "User not found")
		return
	}

	sendToPlayer(playerID, map[string]interface{}{
		"type":     "user_info",
		"user_id":  user.ID,
		"username": user.Username,
		"email":    user.Email,
		"wins":     user.Wins,
		"losses":   user.Losses,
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
