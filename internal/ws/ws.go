// Package ws handles WebSocket connections for real-time game communication.
// It manages player connections, game state synchronization, lobby updates,
// and all game actions (playing cards, giving up, etc.).
package ws

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/gorilla/websocket"
)

// gameStates stores in-memory game state: map[gameID]*GameState
var gameStates = struct {
	sync.Mutex
	states map[string]*GameState
}{states: make(map[string]*GameState)}

// sendNewGameEvent sends new_game event to each player if connected
func sendNewGameEvent(ctx context.Context, gameState *db.GameModel, gameID string) {
	for _, p := range gameState.Players {
		// Check for context cancellation
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Check if player is connected before sending
		connections.Lock()
		conn := connections.connections[p.ID]
		connections.Unlock()

		if conn != nil {
			util.LogDebug("Notifying player about new game", "player_id", p.ID, "game_id", gameID)
			notifyNewGame(ctx, p.ID, gameID)
			// Small delay between messages to avoid overwhelming the connection
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
			// Send initial game state
			broadcastGameState(ctx, p.ID, gameID)
		} else {
			util.LogDebug("Player not connected, skipping notification", "player_id", p.ID, "game_id", gameID)
		}
	}
}

// notifyNewGame sends a new_game event to a player when they join a game.
func notifyNewGame(ctx context.Context, playerID, gameID string) {
	connections.Lock()
	c := connections.connections[playerID]
	connections.Unlock()
	if c == nil {
		return
	}

	ev := map[string]interface{}{"type": "new_game", "game_id": gameID}
	b, err := util.MarshalJSON(ev)
	if err != nil {
		util.LogError("Error marshaling new_game event", err, "player_id", playerID, "game_id", gameID)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(wsConfig.WriteWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogError("Error writing new_game message", err, "player_id", playerID, "game_id", gameID)
		cleanupConnection(playerID, c.ConnID)
	}
}

// broadcastLobby sends the current lobby state to all connected players.
// It fetches lobby entries from the database, enriches them with user information,
// and sends a lobby_update message to all connected WebSocket clients.
func broadcastLobby(ctx context.Context) {
	players, _ := GetLobbyPlayers(ctx)

	ev := map[string]interface{}{"type": "lobby_update", "lobby_players": players}
	b, err := util.MarshalJSON(ev)
	if err != nil {
		util.LogError("Error marshaling lobby_update", err)
		return
	}

	connections.Lock()
	// Create a copy of SafeConnect references to avoid holding lock during writes
	connectsCopy := make(map[string]*SafeConnect, len(connections.connections))
	for k, v := range connections.connections {
		connectsCopy[k] = v
	}
	connections.Unlock()

	// Send to all connections with proper mutex protection
	for pid, c := range connectsCopy {
		if c == nil {
			continue
		}
		c.Mu.Lock()
		_ = c.Conn.SetWriteDeadline(time.Now().Add(wsConfig.WriteWait))
		err := c.Conn.WriteMessage(websocket.TextMessage, b)
		c.Mu.Unlock()
		if err != nil {
			util.LogError("Error writing lobby_update", err, "player_id", pid)
			// Cleanup will handle the disconnect with grace period
			cid := c.ConnID
			go cleanupConnection(pid, cid)
		}
	}
}

// GetLobbyPlayers retrieves all players currently in the lobby with their usernames and statistics.
// Returns a slice of maps containing player information (id, username, ready, wins, losses).
func GetLobbyPlayers(ctx context.Context) ([]map[string]interface{}, error) {
	entries, err := db.LobbyList(ctx)
	if err != nil {
		return nil, fmt.Errorf("get lobby players: %w", err)
	}
	var players []map[string]interface{}
	for _, e := range entries {
		// Get username and stats for this player
		username := getUsernameForPlayerID(e.PlayerID)
		wins := 0
		losses := 0
		ratingVal := e.Rating

		userID, err := auth.GetUserIDFromPlayerIDCached(db.GetConn(), e.PlayerID)
		if err == nil {
			user, err := auth.GetUserByIDCached(db.GetConn(), userID)
			if err == nil {
				wins = user.Wins
				losses = user.Losses
				ratingVal = user.Rating
			}
		}

		players = append(players, map[string]interface{}{
			"id":       e.PlayerID,
			"username": username,
			"ready":    e.Ready,
			"wins":     wins,
			"losses":   losses,
			"rating":   ratingVal,
		})
	}
	return players, nil
}

// GetActiveGameForPlayer finds an active (non-finished) game for a given player.
// Returns the game ID if found, empty string if no active game exists.
// This is a wrapper around db.GetActiveGameForPlayer for backward compatibility.
func GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	return db.GetActiveGameForPlayer(ctx, playerID)
}

func findPlayerInGame(gm *db.GameModel, playerID string) *db.PlayerModel {
	for _, p := range gm.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

// broadcastGameState sends the current game state to a specific player.
// It loads the game from the database and sends all relevant information including
// players, current round, table cards, and the player's hand.
func broadcastGameState(ctx context.Context, playerID, gameID string) {
	// Check for context cancellation
	select {
	case <-ctx.Done():
		util.LogDebug("Context cancelled, skipping broadcast", "player_id", playerID, "game_id", gameID)
		return
	default:
	}

	gameState, err := db.LoadGame(ctx, gameID)
	if err != nil {
		util.LogError("Error loading game for broadcast", err, "player_id", playerID, "game_id", gameID)
		return
	}

	// Get current player's hand
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		return
	}

	// Finished games: never add or sync in-memory gameStates (avoids resurrecting entries after clearGameState).
	if gameState.Finished {
		pendingAttacks := make([]string, len(gameState.PendingAttacks))
		copy(pendingAttacks, gameState.PendingAttacks)
		tableCards := make(map[string]string)

		players := make([]PlayerInfo, 0, len(gameState.Players))
		for _, p := range gameState.Players {
			username := getUsernameForPlayerID(p.ID)
			players = append(players, PlayerInfo{
				ID:       p.ID,
				Username: username,
				HandSize: len(p.Hand),
			})
		}

		msg := buildGameStateMessage(
			gameID,
			player.Hand,
			gameState,
			tableCards,
			pendingAttacks,
			players,
			nil,
		)
		sendGameStateMessage(playerID, msg)
		return
	}

	// Get table cards for current round (attack/defend pairs) and pending attacks
	gameStates.Lock()
	gs, exists := gameStates.states[gameID]
	tableCards := make(map[string]string)
	pendingAttacks := make([]string, 0)
	if !exists || gs == nil {
		// Initialize game state if it doesn't exist (e.g., after server restart or reconnect).
		// All persistent fields (table cards, pending attacks, last defend pair) are hydrated
		// from the database via newGameStateFromModel.
		gs = newGameStateFromModel(gameState)
		gameStates.states[gameID] = gs
		util.LogInfo("Initialized game state (reconnect scenario)",
			"game_id", gameID,
			"pending_attacks", len(gs.pendingAttacks),
			"table_cards", len(gs.attackCards),
		)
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

	// The opponent must not see the selected cards until the attacker ends the turn, only their number.
	pendingCount := len(pendingAttacks)
	if playerID != gameState.AttackerID {
		pendingAttacks = []string{}
	}

	// Build players list with usernames and hand sizes (using optimized structure)
	players := make([]PlayerInfo, 0, len(gameState.Players))
	for _, p := range gameState.Players {
		username := getUsernameForPlayerID(p.ID)
		players = append(players, PlayerInfo{
			ID:       p.ID,
			Username: username,
			HandSize: len(p.Hand), // Include hand size for displaying face-down cards
		})
	}

	// Build optimized game state message
	// Note: gs is already unlocked, but we need to lock it again to read lastDefend fields
	gs.Lock()
	msg := buildGameStateMessage(
		gameID,
		player.Hand,
		gameState,
		tableCards,
		pendingAttacks,
		players,
		gs,
	)
	gs.Unlock()
	msg.PendingCount = pendingCount

	// Send using optimized message structure
	sendGameStateMessage(playerID, msg)
}
