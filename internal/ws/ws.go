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
	tableCards map[string]string // playerID -> card
	round      int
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

	// Check if player has an active game
	activeGameID, err := GetActiveGameForPlayer(playerID)
	if err == nil && activeGameID != "" {
		// Player has an active game, send game state immediately
		log.Printf("Player %s reconnected to active game %s", playerID, activeGameID)
		// Send new_game event first so client knows which game to display
		notifyNewGame(playerID, activeGameID)
		// Then send full game state
		broadcastGameState(playerID, activeGameID)
		// Don't add to lobby if they have an active game
	} else {
		// Put player in lobby (not ready)
		if err := db.LobbyUpsert(playerID, false, 50); err != nil {
			log.Printf("Error upserting player to lobby: %v", err)
		}
		// Update connected flag
		updatePlayerConnected(playerID, true)
		// Broadcast lobby update to all connected players
		broadcastLobby()
	}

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
				// try start
				if gid, err := lobby.TryStartGame(); err == nil && gid != "" {
					// notify players in game by reading game model
					gmobj, err := db.LoadGame(gid)
					if err != nil {
						log.Printf("Error loading game: %v", err)
						continue
					}
					// Initialize game state
					gameStates.Lock()
					gameStates.m[gid] = &gameState{
						tableCards: make(map[string]string),
						round:      0,
					}
					// Set first player as current
					if len(gmobj.Players) > 0 {
						gmobj.CurrentPlayerID = gmobj.Players[0].ID
						gmobj.CurrentRound = 0
						db.SaveGame(gmobj)
					}
					gameStates.Unlock()

					// send new_game event to each player if connected
					for _, p := range gmobj.Players {
						notifyNewGame(p.ID, gid)
						// Send initial game state
						broadcastGameState(p.ID, gid)
					}
					// Broadcast lobby update after game starts (players removed from lobby)
					broadcastLobby()
				}
			case "play_card":
				handlePlayCard(playerID, m)
			case "get_game_state":
				gameID, _ := m["game_id"].(string)
				if gameID != "" {
					broadcastGameState(playerID, gameID)
				}
			case "give_up":
				handleGiveUp(playerID)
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

// NewGameHandler is an HTTP handler for creating new games (deprecated, use CreateNewGameForPlayer instead).
// This function is kept for backward compatibility but is not actively used.
func NewGameHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		http.Error(w, "player_id required", http.StatusBadRequest)
		return
	}

	// Try to start a game with ready players
	gid, err := lobby.TryStartGame()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if gid == "" {
		// Create a new empty game with just this player
		gameID := fmt.Sprintf("game_%d", time.Now().UnixNano())
		gmobj := &db.GameModel{ID: gameID, MaxRounds: 50}
		deck := game.GenerateDeck()
		p := &db.PlayerModel{ID: playerID, Hand: make([]string, 0, 5)}
		for i := 0; i < 5 && len(deck) > 0; i++ {
			p.Hand = append(p.Hand, deck[0])
			deck = deck[1:]
		}
		gmobj.Players = append(gmobj.Players, p)
		if err := db.SaveGame(gmobj); err != nil {
			http.Error(w, fmt.Sprintf("Error saving game: %v", err), http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, `{"game_id":"%s"}`, gameID)
		return
	}

	fmt.Fprintf(w, `{"game_id":"%s"}`, gid)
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
			tableCards: make(map[string]string),
			round:      0,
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
		tableCards: make(map[string]string),
		round:      0,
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

// handlePlayCard processes a card play action from a player.
// It validates the card, checks if it's the player's turn, updates game state,
// evaluates the round, and broadcasts updates to all players.
func handlePlayCard(playerID string, msg wsMsg) {
	card, _ := msg["card"].(string)
	if card == "" {
		log.Printf("Invalid card from player %s", playerID)
		sendErrorToPlayer(playerID, "Invalid card")
		return
	}

	// Find which game this player is in
	gmobj, gameID := findPlayerGame(playerID)
	if gmobj == nil {
		log.Printf("Player %s not in any game", playerID)
		sendErrorToPlayer(playerID, "You are not in any active game")
		return
	}

	if gmobj.Finished {
		log.Printf("Game %s is finished", gameID)
		sendErrorToPlayer(playerID, "Game is finished")
		return
	}

	// Check if it's player's turn
	if gmobj.CurrentPlayerID != "" && gmobj.CurrentPlayerID != playerID {
		log.Printf("Not player %s turn (current: %s)", playerID, gmobj.CurrentPlayerID)
		sendErrorToPlayer(playerID, "Not your turn")
		return
	}

	// Verify player has the card
	player := findPlayerInGame(gmobj, playerID)
	if player == nil {
		log.Printf("Player %s not found in game", playerID)
		sendErrorToPlayer(playerID, "Player not found in game")
		return
	}

	// Check if player has the card
	hasCard := false
	cardIndex := -1
	for i, c := range player.Hand {
		if c == card {
			hasCard = true
			cardIndex = i
			break
		}
	}

	if !hasCard {
		log.Printf("Player %s doesn't have card %s", playerID, card)
		sendErrorToPlayer(playerID, fmt.Sprintf("You don't have card %s", card))
		return
	}

	// Get or create game state (lock for the entire operation to prevent race conditions)
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	if !exists {
		gs = &gameState{
			tableCards: make(map[string]string),
			round:      gmobj.CurrentRound,
		}
		gameStates.m[gameID] = gs
	}
	gameStates.Unlock()

	// Lock game state to check if player already played
	gs.Lock()
	// Check if player already played a card in this round
	if _, alreadyPlayed := gs.tableCards[playerID]; alreadyPlayed {
		gs.Unlock()
		log.Printf("Player %s already played a card in this round", playerID)
		sendErrorToPlayer(playerID, "You already played a card in this round")
		return
	}

	// Remove card from hand
	player.Hand = append(player.Hand[:cardIndex], player.Hand[cardIndex+1:]...)

	// Add card to table
	gs.tableCards[playerID] = card
	tableCardsCopy := make(map[string]string)
	for k, v := range gs.tableCards {
		tableCardsCopy[k] = v
	}
	tableCardsCount := len(gs.tableCards)
	allPlayersPlayed := tableCardsCount >= len(gmobj.Players)
	gs.Unlock()

	// Save updated game state (with card removed from hand)
	if err := db.SaveGame(gmobj); err != nil {
		log.Printf("Error saving game: %v", err)
		sendErrorToPlayer(playerID, "Error saving game state")
		return
	}

	// Check if all players have played
	if allPlayersPlayed {
		// Evaluate round
		gs.Lock()
		winnerID := game.EvaluateRound(gs.tableCards)
		roundCards := make(map[string]string)
		for k, v := range gs.tableCards {
			roundCards[k] = v
		}
		gs.Unlock()

		if winnerID != "" {
			// Reload game to get latest state
			updatedGame, err := db.LoadGame(gameID)
			if err != nil {
				log.Printf("Error reloading game: %v", err)
				return
			}

			// Update winner's score
			winner := findPlayerInGame(updatedGame, winnerID)
			if winner != nil {
				winner.Score++
			}

			// Save round to database
			if err := db.SaveRound(gameID, updatedGame.CurrentRound, roundCards, winnerID); err != nil {
				log.Printf("Error saving round: %v", err)
			}

			// Clear table for next round
			gs.Lock()
			gs.tableCards = make(map[string]string)
			gs.round = updatedGame.CurrentRound + 1
			gs.Unlock()

			// Update game
			updatedGame.CurrentRound++
			gameJustFinished := false
			var overallWinnerID string

			if updatedGame.CurrentRound >= updatedGame.MaxRounds {
				// Game finished - find overall winner
				maxScore := -1
				for _, p := range updatedGame.Players {
					if p.Score > maxScore {
						maxScore = p.Score
						overallWinnerID = p.ID
					}
				}
				updatedGame.WinnerID = overallWinnerID
				updatedGame.Finished = true
				updatedGame.CurrentPlayerID = "" // No more turns
				gameJustFinished = true
			} else {
				// Set next player to the winner of this round (they start next round)
				updatedGame.CurrentPlayerID = winnerID
			}

			// Save game first
			if err := db.SaveGame(updatedGame); err != nil {
				log.Printf("Error saving game after round: %v", err)
				return
			}

			// Update user statistics AFTER game is saved successfully
			// Only update if game just finished (not already finished)
			if gameJustFinished {
				updateUserStatistics(updatedGame, overallWinnerID)
			}

			// Use updated game for broadcasting
			gmobj = updatedGame
		}
	} else {
		// Not all players have played - set next player
		// Reload game to ensure we have latest state
		updatedGame, err := db.LoadGame(gameID)
		if err != nil {
			log.Printf("Error reloading game: %v", err)
			return
		}

		// Find next player in sequence
		currentIdx := findPlayerIndex(updatedGame, playerID)
		if currentIdx == -1 {
			log.Printf("Player %s not found in game players list", playerID)
			return
		}

		// Set next player (round-robin)
		nextPlayerIdx := (currentIdx + 1) % len(updatedGame.Players)
		updatedGame.CurrentPlayerID = updatedGame.Players[nextPlayerIdx].ID

		if err := db.SaveGame(updatedGame); err != nil {
			log.Printf("Error saving game: %v", err)
			return
		}

		// Use updated game for broadcasting
		gmobj = updatedGame
	}

	// Broadcast updated game state to all players
	for _, p := range gmobj.Players {
		broadcastGameState(p.ID, gameID)
	}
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

	// Find the winner (first other player, or player with highest score if multiple)
	var winnerID string
	maxScore := -1
	for _, p := range gmobj.Players {
		if p.ID != playerID {
			if winnerID == "" || p.Score > maxScore {
				winnerID = p.ID
				maxScore = p.Score
			}
		}
	}

	// If no other players (shouldn't happen, but handle it)
	if winnerID == "" {
		log.Printf("No winner found when player %s gave up in game %s", playerID, gameID)
		sendErrorToPlayer(playerID, "Cannot give up: no other players in game")
		return
	}

	// Mark game as finished
	gmobj.Finished = true
	gmobj.WinnerID = winnerID
	gmobj.CurrentPlayerID = "" // No more turns

	// Save game state first
	if err := db.SaveGame(gmobj); err != nil {
		log.Printf("Error saving game after give up: %v", err)
		sendErrorToPlayer(playerID, "Error processing give up")
		return
	}

	// Update user statistics AFTER game is saved successfully
	updateUserStatistics(gmobj, winnerID)

	// Broadcast updated game state to all players
	for _, p := range gmobj.Players {
		broadcastGameState(p.ID, gameID)
	}

	log.Printf("Player %s gave up in game %s. Winner: %s", playerID, gameID, winnerID)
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

	// Get table cards for current round
	gameStates.Lock()
	gs, exists := gameStates.m[gameID]
	tableCards := make(map[string]string)
	if exists {
		gs.Lock()
		for k, v := range gs.tableCards {
			tableCards[k] = v
		}
		gs.Unlock()
	}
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
		"type":           "game_state",
		"game_id":        gameID,
		"hand":           player.Hand,
		"round":          gmobj.CurrentRound,
		"max_rounds":     gmobj.MaxRounds,
		"current_player": gmobj.CurrentPlayerID,
		"table_cards":    tableCards,
		"scores":         scores,
		"players":        players,
		"finished":       gmobj.Finished,
		"winner":         gmobj.WinnerID,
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
