// Package ws handles WebSocket connections for real-time game communication.
// It manages player connections, game state synchronization, lobby updates,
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
)

// updateUserStatistics updates win/loss counters for all players when a game finishes.
// This should only be called once when a game finishes
func updateUserStatistics(gm *db.GameModel, winnerID string) {
	if !gm.Finished {
		log.Printf("Warning: updateUserStatistics called for unfinished game %s", gm.ID)
		return
	}

	log.Printf("Updating statistics for game %s: winner is %s", gm.ID, winnerID)

	for _, p := range gm.Players {
		userID, err := auth.GetUserIDFromPlayerID(db.Conn, p.ID)
		if err != nil {
			log.Printf("Error getting user ID for player %s: %v (player may not be associated with a user)", p.ID, err)
			continue
		}

		if p.ID == winnerID {
			// Increment win for winner
			if err := auth.IncrementWin(db.Conn, userID); err != nil {
				log.Printf("Error incrementing win for user %s (player %s): %v", userID, p.ID, err)
			} else {
				log.Printf("✅ Incremented win for user %s (player %s)", userID, p.ID)
			}
		} else {
			// Increment loss for losers
			if err := auth.IncrementLoss(db.Conn, userID); err != nil {
				log.Printf("Error incrementing loss for user %s (player %s): %v", userID, p.ID, err)
			} else {
				log.Printf("✅ Incremented loss for user %s (player %s)", userID, p.ID)
			}
		}
	}
}

var upgrader = websocket.Upgrader{
	CheckOrigin:     func(r *http.Request) bool { return true },
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

const (
	// Time allowed to write a message to the peer
	writeWait = 10 * time.Second
	// Time allowed to read the next pong message from the peer
	pongWait = 60 * time.Second
	// Send pings to peer with this period (must be less than pongWait)
	pingPeriod = (pongWait * 9) / 10
	// Maximum message size allowed from peer
	maxMessageSize = 512
)

// active connections: map[playerID]*websocket.Conn
var conns = struct {
	sync.Mutex
	m map[string]*websocket.Conn
}{m: make(map[string]*websocket.Conn)}

// pending disconnections: map[playerID]*time.Timer
// Used to give players 5 seconds to reconnect before removing from lobby
var pendingDisconnects = struct {
	sync.Mutex
	m map[string]*time.Timer
}{m: make(map[string]*time.Timer)}

// game state: map[gameID]*gameState
type gameState struct {
	sync.Mutex
	attackCards    map[string]string // attacker card -> defender card (empty if not defended) - committed cards on board
	pendingAttacks []string          // cards selected by attacker but not yet committed (not on board yet)
	round          int
}

var gameStates = struct {
	sync.Mutex
	m map[string]*gameState
}{m: make(map[string]*gameState)}

// wsMsg represents a WebSocket message as a map of string keys to interface{} values.
type wsMsg map[string]interface{}

// WsHandler handles WebSocket connection upgrades and manages the connection lifecycle.
// It validates JWT tokens, upgrades HTTP connections to WebSocket, and starts
// goroutines for reading messages and sending pings. The token can be provided
// either as a query parameter (?token=...) or in the Authorization header.
func WsHandler(w http.ResponseWriter, r *http.Request) {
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

	conns.Lock()
	// Close existing connection if player reconnects
	if oldConn, exists := conns.m[playerID]; exists {
		oldConn.Close()
	}
	conns.m[playerID] = conn
	conns.Unlock()

	// Cancel any pending disconnect timer if player reconnects
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.m[playerID]; exists {
		timer.Stop()
		delete(pendingDisconnects.m, playerID)
		log.Printf("Player %s reconnected, cancelled pending disconnect", playerID)
	}
	pendingDisconnects.Unlock()

	// Update connected flag in database
	updatePlayerConnected(playerID, true)

	// Configure connection
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	conn.SetReadLimit(maxMessageSize)

	// Check if player has an active game (only non-finished games)
	activeGameID, err := GetActiveGameForPlayer(playerID)
	if err == nil && activeGameID != "" {
		// Verify the game is not finished (double-check)
		gmobj, err := db.LoadGame(activeGameID)
		if err != nil {
			log.Printf("Error loading game %s on reconnect: %v", activeGameID, err)
			// Fall through to lobby
		} else if gmobj.Finished {
			log.Printf("Player %s tried to reconnect to finished game %s, ignoring and clearing from session", playerID, activeGameID)
			// Game is finished, don't reconnect - clear the game from player's session
			// Remove player from game_players table for this finished game
			_, err = db.Conn.Exec(`DELETE FROM game_players WHERE player_id = $1 AND game_id = $2`, playerID, activeGameID)
			if err != nil {
				log.Printf("Error removing player %s from finished game %s: %v", playerID, activeGameID, err)
			}
			// Fall through to lobby
		} else {
			// Player has an active non-finished game, send game state immediately
			log.Printf("Player %s reconnected to active game %s", playerID, activeGameID)

			// Ensure game state is initialized in memory
			gameStates.Lock()
			_, exists := gameStates.m[activeGameID]
			if !exists {
				// Load pending attacks from database
				pendingAttacksFromDB := make([]string, len(gmobj.PendingAttacks))
				copy(pendingAttacksFromDB, gmobj.PendingAttacks)
				gameStates.m[activeGameID] = &gameState{
					attackCards:    make(map[string]string),
					pendingAttacks: pendingAttacksFromDB,
					round:          gmobj.CurrentRound,
				}
				log.Printf("Initialized game state for game %s on reconnect with %d pending attacks", activeGameID, len(pendingAttacksFromDB))
			}
			gameStates.Unlock()

			// Send new_game event first so client knows which game to display
			notifyNewGame(playerID, activeGameID)
			// Small delay to ensure client is ready, then send full game state
			go func() {
				time.Sleep(100 * time.Millisecond)
				broadcastGameState(playerID, activeGameID)
			}()
			// Don't add to lobby if they have an active game
			return
		}
	}

	// No active game or game is finished - add to lobby
	// Put player in lobby and automatically set as ready (searching for game)
	if err := db.LobbyUpsert(playerID, true, 50); err != nil {
		log.Printf("Error upserting player to lobby: %v", err)
	} else {
		log.Printf("Player %s joined lobby and set as ready", playerID)
	}
	// Update connected flag
	updatePlayerConnected(playerID, true)
	// Broadcast lobby update to all connected players
	broadcastLobby()
	// Try to start a game if enough players are ready
	// Use a goroutine to avoid blocking the connection handler
	go func() {
		// Small delay to ensure both players are fully connected
		time.Sleep(200 * time.Millisecond)
		if gid, err := lobby.TryStartGame(); err == nil && gid != "" {
			log.Printf("Game %s started! Notifying all players...", gid)
			// Game started! Notify all players
			gmobj, err := db.LoadGame(gid)
			if err != nil {
				log.Printf("Error loading game: %v", err)
				return
			}

			// Initialize game state
			gameStates.Lock()
			gameStates.m[gid] = &gameState{
				attackCards:    make(map[string]string),
				pendingAttacks: make([]string, 0),
				round:          0,
			}
			gameStates.Unlock()

			// Reload game to ensure we have the latest state (with attacker/defender set and pending attacks)
			gmobj, err = db.LoadGame(gid)
			if err != nil {
				log.Printf("Error reloading game: %v", err)
				return
			}
			// Update pending attacks in game state from database
			gameStates.Lock()
			if gs, exists := gameStates.m[gid]; exists {
				gs.Lock()
				gs.pendingAttacks = make([]string, len(gmobj.PendingAttacks))
				copy(gs.pendingAttacks, gmobj.PendingAttacks)
				gs.Unlock()
			}
			gameStates.Unlock()

			// Send new_game event to each player if connected
			for _, p := range gmobj.Players {
				// Check if player is connected before sending
				conns.Lock()
				conn := conns.m[p.ID]
				conns.Unlock()

				if conn != nil {
					log.Printf("Notifying player %s about new game %s", p.ID, gid)
					notifyNewGame(p.ID, gid)
					// Small delay between messages to avoid overwhelming the connection
					time.Sleep(100 * time.Millisecond)
					// Send initial game state
					broadcastGameState(p.ID, gid)
				} else {
					log.Printf("Player %s not connected, skipping notification", p.ID)
				}
			}
			// Broadcast lobby update after game starts (players removed from lobby)
			broadcastLobby()
		} else if err != nil {
			log.Printf("Error trying to start game: %v", err)
		}
	}()

	// Cleanup on exit
	defer cleanupConnection(playerID)

	// Start ping ticker
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	// Start reader goroutine
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Printf("WebSocket read error: %v", err)
				}
				return
			}

			var m wsMsg
			if err := json.Unmarshal(msg, &m); err != nil {
				log.Printf("Error unmarshaling message: %v", err)
				continue
			}

			t, _ := m["type"].(string)
			switch t {
			case "set_ready":
				// This is still supported for backward compatibility, but players are auto-ready when they connect
				ready, _ := m["ready"].(bool)
				roundsF, _ := m["rounds"].(float64)
				rounds := int(roundsF)
				// Default to 50 rounds if not provided or invalid
				if rounds <= 0 {
					rounds = 50
				}
				if err := db.LobbyUpsert(playerID, ready, rounds); err != nil {
					log.Printf("Error updating lobby status: %v", err)
					continue
				}
				broadcastLobby()
				// Try to start game if enough players are ready
				// Use a goroutine to avoid blocking message handling
				go func() {
					// Small delay to ensure both players are fully connected
					time.Sleep(200 * time.Millisecond)
					if gid, err := lobby.TryStartGame(); err == nil && gid != "" {
						log.Printf("Game %s started from set_ready! Notifying all players...", gid)
						// notify players in game by reading game model
						gmobj, err := db.LoadGame(gid)
						if err != nil {
							log.Printf("Error loading game: %v", err)
							return
						}
						// Initialize game state
						gameStates.Lock()
						gameStates.m[gid] = &gameState{
							attackCards:    make(map[string]string),
							pendingAttacks: make([]string, 0),
							round:          0,
						}
						gameStates.Unlock()

						// Reload game to ensure we have the latest state (with attacker/defender set)
						gmobj, err = db.LoadGame(gid)
						if err != nil {
							log.Printf("Error reloading game: %v", err)
							return
						}

						// send new_game event to each player if connected
						for _, p := range gmobj.Players {
							// Check if player is connected before sending
							conns.Lock()
							conn := conns.m[p.ID]
							conns.Unlock()

							if conn != nil {
								log.Printf("Notifying player %s about new game %s", p.ID, gid)
								notifyNewGame(p.ID, gid)
								// Small delay between messages to avoid overwhelming the connection
								time.Sleep(100 * time.Millisecond)
								// Send initial game state
								broadcastGameState(p.ID, gid)
							} else {
								log.Printf("Player %s not connected, skipping notification", p.ID)
							}
						}
						// Broadcast lobby update after game starts (players removed from lobby)
						broadcastLobby()
					}
				}()
			case "play_card":
				handlePlayCardDurak(playerID, m)
			case "end_turn":
				handleEndTurn(playerID, m)
			case "get_game_state":
				gameID, _ := m["game_id"].(string)
				if gameID != "" {
					// Check if game is finished - don't allow reconnection to finished games
					gmobj, err := db.LoadGame(gameID)
					if err != nil {
						sendErrorToPlayer(playerID, "Game not found")
						continue
					}

					if gmobj.Finished {
						sendErrorToPlayer(playerID, "Cannot reconnect to finished game")
						log.Printf("Player %s tried to get state for finished game %s", playerID, gameID)
						// Remove player from game_players table for this finished game
						_, err = db.Conn.Exec(`DELETE FROM game_players WHERE player_id = $1 AND game_id = $2`, playerID, gameID)
						if err != nil {
							log.Printf("Error removing player %s from finished game %s: %v", playerID, gameID, err)
						}
						continue
					}

					// Ensure game state is initialized before sending
					gameStates.Lock()
					_, exists := gameStates.m[gameID]
					if !exists {
						// Load pending attacks from database
						pendingAttacksFromDB := make([]string, len(gmobj.PendingAttacks))
						copy(pendingAttacksFromDB, gmobj.PendingAttacks)
						gameStates.m[gameID] = &gameState{
							attackCards:    make(map[string]string),
							pendingAttacks: pendingAttacksFromDB,
							round:          gmobj.CurrentRound,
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
			}
		}
	}()

	// Handle ping/pong and connection closure
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			conns.Lock()
			c := conns.m[playerID]
			conns.Unlock()
			if c == nil {
				return
			}
			if err := c.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(writeWait)); err != nil {
				log.Printf("Error sending ping: %v", err)
				return
			}
		}
	}
}

// updatePlayerConnected updates the connected flag in the database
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

// removePlayerFromLobby removes player from lobby and updates connected flag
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
	conns.Lock()
	connExists := false
	if conn, exists := conns.m[playerID]; exists {
		connExists = true
		delete(conns.m, playerID)
		conn.Close()
	}
	conns.Unlock()

	// Only schedule removal if connection existed
	if connExists {
		// Check if there's already a pending disconnect timer
		pendingDisconnects.Lock()
		if _, exists := pendingDisconnects.m[playerID]; exists {
			// Timer already exists, don't create another one
			pendingDisconnects.Unlock()
			return
		}

		// Create a timer to remove player after 5 seconds
		timer := time.AfterFunc(ReconnectGracePeriod, func() {
			// Check if player reconnected
			conns.Lock()
			_, stillConnected := conns.m[playerID]
			conns.Unlock()

			if !stillConnected {
				// Player didn't reconnect, remove from lobby
				removePlayerFromLobby(playerID)
			}

			// Clean up timer
			pendingDisconnects.Lock()
			delete(pendingDisconnects.m, playerID)
			pendingDisconnects.Unlock()
		})

		pendingDisconnects.m[playerID] = timer
		pendingDisconnects.Unlock()

		log.Printf("Player %s disconnected, will be removed from lobby in 5 seconds if not reconnected", playerID)
	}
}

// notifyNewGame sends a new_game event to a player when they join a game.
func notifyNewGame(playerID, gameID string) {
	conns.Lock()
	c := conns.m[playerID]
	conns.Unlock()
	if c == nil {
		return
	}

	c.SetWriteDeadline(time.Now().Add(writeWait))
	ev := map[string]interface{}{"type": "new_game", "game_id": gameID}
	b, err := json.Marshal(ev)
	if err != nil {
		log.Printf("Error marshaling new_game event: %v", err)
		return
	}

	if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
		log.Printf("Error writing new_game message to %s: %v", playerID, err)
		cleanupConnection(playerID)
	}
}

// broadcastLobby sends the current lobby state to all connected players.
// It fetches lobby entries from the database, enriches them with user information,
// and sends a lobby_update message to all connected WebSocket clients.
func broadcastLobby() {
	entries, err := db.LobbyList()
	if err != nil {
		log.Printf("Error getting lobby list: %v", err)
		return
	}

	players := make([]map[string]interface{}, 0, len(entries))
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

	ev := map[string]interface{}{"type": "lobby_update", "lobby_players": players}
	b, err := json.Marshal(ev)
	if err != nil {
		log.Printf("Error marshaling lobby_update: %v", err)
		return
	}

	conns.Lock()
	// Create a copy of connections to avoid holding lock during writes
	connsCopy := make(map[string]*websocket.Conn, len(conns.m))
	for k, v := range conns.m {
		connsCopy[k] = v
	}
	conns.Unlock()

	// Send to all connections
	for pid, c := range connsCopy {
		c.SetWriteDeadline(time.Now().Add(writeWait))
		if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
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
	if err := db.LobbyUpsert(playerID, true, 50); err != nil {
		return "", fmt.Errorf("failed to add player to lobby: %w", err)
	}

	// Try to start a game with ready players from database
	gid, err := lobby.TryStartGame()
	if err != nil {
		return "", fmt.Errorf("failed to start game: %w", err)
	}

	if gid != "" {
		// Game started with multiple players
		// Initialize game state
		gmobj, err := db.LoadGame(gid)
		if err != nil {
			return "", fmt.Errorf("failed to load game: %w", err)
		}

		gameStates.Lock()
		gameStates.m[gid] = &gameState{
			attackCards:    make(map[string]string),
			pendingAttacks: make([]string, 0),
			round:          0,
		}
		// Set first player as current
		if len(gmobj.Players) > 0 {
			gmobj.CurrentPlayerID = gmobj.Players[0].ID
			gmobj.CurrentRound = 0
			if err := db.SaveGame(gmobj); err != nil {
				gameStates.Unlock()
				return "", fmt.Errorf("failed to save game: %w", err)
			}
		}
		gameStates.Unlock()

		return gid, nil
	}

	// No game could be started (not enough ready players)
	// Create a single-player game for this player
	gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())
	gmobj := &db.GameModel{
		ID:           gameID,
		MaxRounds:    50,
		CurrentRound: 0,
	}
	deck := game.GenerateDeck()
	p := &db.PlayerModel{
		ID:        playerID,
		Hand:      make([]string, 0, 5),
		Connected: true,
	}
	for i := 0; i < 5 && len(deck) > 0; i++ {
		p.Hand = append(p.Hand, deck[0])
		deck = deck[1:]
	}
	gmobj.Players = append(gmobj.Players, p)
	gmobj.CurrentPlayerID = playerID

	if err := db.SaveGame(gmobj); err != nil {
		return "", fmt.Errorf("failed to save game: %w", err)
	}

	// Initialize game state
	gameStates.Lock()
	gameStates.m[gameID] = &gameState{
		attackCards: make(map[string]string),
		round:       0,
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

// handlePlayCard is deprecated - redirects to handlePlayCardDurak
// Kept for backward compatibility
func handlePlayCard(playerID string, msg wsMsg) {
	handlePlayCardDurak(playerID, msg)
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

	gmobj, err := db.LoadGame(gameID)
	if err != nil {
		log.Printf("Error loading game: %v", err)
		return nil, ""
	}

	return gmobj, gameID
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

// handleGiveUp handles when a player gives up
// handleGiveUp processes a player's surrender action.
// It ends the game, assigns a loss to the surrendering player and a win to the opponent(s),
// updates statistics, and broadcasts the final game state.
func handleGiveUp(playerID string) {
	// Find active game for this player
	gmobj, gameID := findPlayerGame(playerID)
	if gmobj == nil || gameID == "" {
		sendErrorToPlayer(playerID, "No active game found")
		return
	}

	// Check if game is already finished
	if gmobj.Finished {
		sendErrorToPlayer(playerID, "Game is already finished")
		return
	}

	// Find the giving up player
	givingUpPlayer := findPlayerInGame(gmobj, playerID)
	if givingUpPlayer == nil {
		sendErrorToPlayer(playerID, "Player not found in game")
		return
	}

	// In Durak, when a player gives up, they are the loser (durak)
	// The "winner" field stores the loser ID (for consistency with Durak rules)
	loserID := playerID

	// Mark game as finished
	gmobj.Finished = true
	gmobj.WinnerID = loserID   // In Durak, "winner" is actually the loser (durak)
	gmobj.CurrentPlayerID = "" // No more turns
	gmobj.AttackerID = ""
	gmobj.DefenderID = ""
	gmobj.Phase = "finished"

	// Clear any pending attacks and table cards
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	if exists {
		gs.Lock()
		gs.attackCards = make(map[string]string)
		gs.pendingAttacks = make([]string, 0)
		gs.Unlock()
	}
	gameStates.Unlock()
	gmobj.PendingAttacks = make([]string, 0) // Clear in database model

	// Save game state first
	if err := db.SaveGame(gmobj); err != nil {
		log.Printf("Error saving game after give up: %v", err)
		sendErrorToPlayer(playerID, "Error processing give up")
		return
	}

	// Update user statistics: loser (who gave up) gets a loss, others get wins
	for _, p := range gmobj.Players {
		userID, err := auth.GetUserIDFromPlayerID(db.Conn, p.ID)
		if err != nil {
			log.Printf("Error getting user ID for player %s: %v", p.ID, err)
			continue
		}
		if p.ID == loserID {
			// Player who gave up gets a loss
			auth.IncrementLoss(db.Conn, userID)
			log.Printf("Player %s (user %s) got a loss for giving up", p.ID, userID)
		} else {
			// Other players get wins
			auth.IncrementWin(db.Conn, userID)
			log.Printf("Player %s (user %s) got a win (opponent gave up)", p.ID, userID)
		}
	}

	// Broadcast updated game state to all players
	for _, p := range gmobj.Players {
		broadcastGameState(p.ID, gameID)
	}

	log.Printf("Player %s gave up in game %s. Loser (durak): %s", playerID, gameID, loserID)
}

// handleLeaveLobby removes player from lobby immediately
func handleLeaveLobby(playerID string) {
	// Cancel any pending disconnect timer since user explicitly left
	pendingDisconnects.Lock()
	if timer, exists := pendingDisconnects.m[playerID]; exists {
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
	gmobj, err := db.LoadGame(gameID)
	if err != nil {
		log.Printf("Error loading game for broadcast: %v", err)
		return
	}

	// Get current player's hand
	player := findPlayerInGame(gmobj, playerID)
	if player == nil {
		return
	}

	// Get table cards for current round (attack/defend pairs) and pending attacks
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	tableCards := make(map[string]string)
	pendingAttacks := make([]string, 0)
	if !exists {
		// Initialize game state if it doesn't exist (e.g., after server restart or reconnect)
		// Load pending attacks from database
		pendingAttacksFromDB := make([]string, len(gmobj.PendingAttacks))
		copy(pendingAttacksFromDB, gmobj.PendingAttacks)

		gs = &gameState{
			attackCards:    make(map[string]string),
			pendingAttacks: pendingAttacksFromDB,
			round:          gmobj.CurrentRound,
		}
		gameStates.m[gameID] = gs
		log.Printf("Initialized game state for game %s (reconnect scenario) with %d pending attacks", gameID, len(pendingAttacksFromDB))
	} else {
		// Sync pending attacks from database to in-memory state if database has newer data
		// (This ensures consistency after reconnect)
		gs.Lock()
		if len(gmobj.PendingAttacks) > 0 && len(gs.pendingAttacks) == 0 {
			// Database has pending attacks but memory doesn't - restore from database
			gs.pendingAttacks = make([]string, len(gmobj.PendingAttacks))
			copy(gs.pendingAttacks, gmobj.PendingAttacks)
			log.Printf("Restored %d pending attacks from database for game %s", len(gmobj.PendingAttacks), gameID)
		} else if len(gs.pendingAttacks) > 0 {
			// Memory has pending attacks - sync to database model
			gmobj.PendingAttacks = make([]string, len(gs.pendingAttacks))
			copy(gmobj.PendingAttacks, gs.pendingAttacks)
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
	for _, p := range gmobj.Players {
		scores[p.ID] = p.Score
	}

	// Build players list with usernames
	players := make([]map[string]interface{}, 0, len(gmobj.Players))
	for _, p := range gmobj.Players {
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
		"round":           gmobj.CurrentRound,
		"max_rounds":      gmobj.MaxRounds,
		"current_player":  gmobj.CurrentPlayerID,
		"attacker_id":     gmobj.AttackerID,
		"defender_id":     gmobj.DefenderID,
		"phase":           gmobj.Phase,
		"trump_suit":      gmobj.TrumpSuit,
		"deck_size":       len(gmobj.Deck),
		"table_cards":     tableCards,
		"pending_attacks": pendingAttacks,
		"scores":          scores,
		"players":         players,
		"finished":        gmobj.Finished,
		"winner":          gmobj.WinnerID,
	}

	sendToPlayer(playerID, ev)
}

func sendToPlayer(playerID string, data map[string]interface{}) {
	conns.Lock()
	c := conns.m[playerID]
	conns.Unlock()

	if c == nil {
		return
	}

	c.SetWriteDeadline(time.Now().Add(writeWait))
	b, err := json.Marshal(data)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		return
	}

	if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
		log.Printf("Error writing message to %s: %v", playerID, err)
		cleanupConnection(playerID)
	}
}
