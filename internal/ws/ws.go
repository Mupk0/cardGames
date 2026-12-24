// Package ws handles WebSocket connections for real-time game communication.
// It manages player connections, game state synchronization, lobby updates,
// and all game actions (playing cards, giving up, etc.).
package ws

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Mupk0/cardsGo/internal/auth"
	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/util"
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
			util.LogDebugContext(ctx, "Notifying player about new game", "player_id", p.ID, "game_id", gameID)
			notifyNewGame(ctx, p.ID, gameID)
			// Small delay between messages to avoid overwhelming the connection
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
			// Send initial game state
			sendCurrentGameState(ctx, p.ID, gameID)
		} else {
			util.LogDebugContext(ctx, "Player not connected, skipping notification", "player_id", p.ID, "game_id", gameID)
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
		util.LogErrorContext(ctx, "Error marshaling new_game event", err, "player_id", playerID, "game_id", gameID)
		return
	}

	c.Mu.Lock()
	_ = c.Conn.SetWriteDeadline(time.Now().Add(wsConfig.WriteWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogErrorContext(ctx, "Error writing new_game message", err, "player_id", playerID, "game_id", gameID)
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
		util.LogErrorContext(ctx, "Error marshaling lobby_update", err)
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
			util.LogErrorContext(ctx, "Error writing lobby_update", err, "player_id", pid)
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

// sendCurrentGameState loads the game and sends it to a player. The caller must not hold the game lock.
func sendCurrentGameState(ctx context.Context, playerID, gameID string) {
	unlock := lockGame(gameID)
	defer unlock()
	gameState, err := db.LoadGame(ctx, gameID)
	if err != nil {
		util.LogErrorContext(ctx, "Error loading game for broadcast", err, "player_id", playerID, "game_id", gameID)
		return
	}
	broadcastGameState(ctx, playerID, gameState)
}

// broadcastGameState sends the current game state to a specific player.
// gameState must be exactly what is stored in the database: just loaded, or just saved with
// persistGame or finishGame and not changed since.
//
// The caller must hold the game lock, otherwise an older state may arrive after a newer one.
func broadcastGameState(ctx context.Context, playerID string, gameState *db.GameModel) {
	// Check for context cancellation
	select {
	case <-ctx.Done():
		util.LogDebugContext(ctx, "Context cancelled, skipping broadcast", "player_id", playerID, "game_id", gameState.ID)
		return
	default:
	}

	// Get current player's hand
	player := findPlayerInGame(gameState, playerID)
	if player == nil {
		return
	}

	tableCards := gameState.TableCards
	if gameState.Finished || tableCards == nil {
		tableCards = map[string]string{}
	}

	// The opponent must not see the selected cards until the attacker ends the turn, only their number.
	pendingAttacks := gameState.PendingAttacks
	if pendingAttacks == nil || playerID != gameState.AttackerID {
		pendingAttacks = []string{}
	}

	// Build players list with usernames and hand sizes (using optimized structure)
	players := make([]PlayerInfo, 0, len(gameState.Players))
	for _, p := range gameState.Players {
		players = append(players, PlayerInfo{
			ID:       p.ID,
			Username: getUsernameForPlayerID(p.ID),
			HandSize: len(p.Hand), // Include hand size for displaying face-down cards
		})
	}

	msg := buildGameStateMessage(gameState.ID, player.Hand, gameState, tableCards, pendingAttacks, players)
	msg.PendingCount = len(gameState.PendingAttacks)
	sendGameStateMessage(playerID, msg)
}
