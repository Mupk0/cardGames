// Package ws helper functions for game state management and message sending.
package ws

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/gorilla/websocket"
)

// WebSocketMessage represents a WebSocket message as a map of string keys to interface{} values.
type WebSocketMessage map[string]interface{}

// GameState game state: map[gameID]*GameState

type GameState struct {
	sync.Mutex
	attackCards      map[string]string // attacker card -> defender card (empty if not defended) - committed cards on board
	pendingAttacks   []string          // cards selected by attacker but not yet committed (not on board yet)
	round            int
	lastDefendAttack string // Last attack card that was defended
	lastDefendCard   string // Last card used to defend

	// missedTurns counts consecutive timeouts per player. It is not persisted: after a server restart
	// players get a fresh chance to return.
	missedTurns map[string]int
}

func (gs *GameState) missedTurnCount(playerID string) int {
	gs.Lock()
	defer gs.Unlock()
	return gs.missedTurns[playerID]
}

func (gs *GameState) recordMissedTurn(playerID string) {
	gs.Lock()
	defer gs.Unlock()
	if gs.missedTurns == nil {
		gs.missedTurns = make(map[string]int)
	}
	gs.missedTurns[playerID]++
}

// recordPlayedTurn is called for real moves only. Selecting an attack card without ending the turn
// does not count, otherwise a player could stall the game forever.
func (gs *GameState) recordPlayedTurn(playerID string) {
	gs.Lock()
	defer gs.Unlock()
	delete(gs.missedTurns, playerID)
}

// SafeConnect wraps a WebSocket connection with thread-safe access.
type SafeConnect struct {
	Conn     *websocket.Conn
	Mu       sync.Mutex
	Token    string // JWT access token for this connection (required for all connections)
	ClientIP string // IP used for per-IP connection limits (may be empty if limits disabled)
	ConnID   int64  // unique per WebSocketHandler invocation; avoids stale cleanup removing a replacement connection
}

// sendToPlayer sends a message to a specific player via WebSocket.
// Uses optimized JSON marshaling for better performance.
func sendToPlayer(ctx context.Context, playerID string, data map[string]interface{}) {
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
	_ = c.Conn.SetWriteDeadline(time.Now().Add(wsConfig.WriteWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogError("Error writing message", err, "player_id", playerID)
		// Now safe to call cleanup (no locked mutex)
		cleanupConnection(playerID, c.ConnID)
	}
}

// sendErrorToPlayer sends an error message to a specific player via WebSocket.
func sendErrorToPlayer(ctx context.Context, playerID string, message string) {
	sendToPlayer(ctx, playerID, map[string]interface{}{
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
	_ = c.Conn.SetWriteDeadline(time.Now().Add(wsConfig.WriteWait))
	err = c.Conn.WriteMessage(websocket.TextMessage, b)
	c.Mu.Unlock()

	if err != nil {
		util.LogError("Error writing game state message", err, "player_id", playerID)
		cleanupConnection(playerID, c.ConnID)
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

// lockPlayerGame finds the player's active game, locks it (see lockGame) and loads it. If there is no
// active game, it returns nil and there is nothing to unlock.
func lockPlayerGame(ctx context.Context, playerID string) (gameState *db.GameModel, gameID string, unlock func()) {
	gameID, err := GetActiveGameForPlayer(ctx, playerID)
	if err != nil || gameID == "" {
		return nil, "", nil
	}

	unlock = lockGame(gameID)
	gameState, err = db.LoadGame(ctx, gameID)
	if err != nil {
		unlock()
		util.LogError("Error loading the player's game", err, "player_id", playerID, "game_id", gameID)
		return nil, "", nil
	}

	return gameState, gameID, unlock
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

// persistGame snapshots the in-memory GameState for the given gameID into the
// supplied GameModel and persists it via db.SaveGame. It is the single
// supported way to write a game from any WebSocket handler so that the contract
// "table_cards / pending_attacks / last_defend_* are always up to date in the
// database" cannot be silently broken by forgetting to copy a field.
//
// Callers MUST NOT hold gs.Lock when invoking this function: persistGame locks
// the in-memory state itself to take a consistent snapshot.
//
// If no in-memory state exists (e.g. the handler already cleared it because
// the game finished), the supplied GameModel is saved as-is, which is the
// correct behaviour: the game is over and only the final fields matter.
//
// If saving fails, the in-memory state is dropped: it already contains the rejected change, while the
// next action must start from what is stored in the database.
func persistGame(ctx context.Context, gameID string, gm *db.GameModel) error {
	snapshotGameState(gameID, gm)
	if err := db.SaveGame(ctx, gm); err != nil {
		clearGameState(gameID)
		return err
	}
	return nil
}

// snapshotGameState copies the in-memory table state, if any, into gm.
func snapshotGameState(gameID string, gm *db.GameModel) {
	gameStates.Lock()
	gs := gameStates.states[gameID]
	gameStates.Unlock()

	if gs != nil {
		gs.Lock()
		tableCards := make(map[string]string, len(gs.attackCards))
		for k, v := range gs.attackCards {
			tableCards[k] = v
		}
		pending := make([]string, len(gs.pendingAttacks))
		copy(pending, gs.pendingAttacks)
		lastDefendAttack := gs.lastDefendAttack
		lastDefendCard := gs.lastDefendCard
		gs.Unlock()

		gm.TableCards = tableCards
		gm.PendingAttacks = pending
		gm.LastDefendAttack = lastDefendAttack
		gm.LastDefendCard = lastDefendCard
	}
}

// clearGameState clears and removes the in-memory game state for a given game ID.
// This is used when a game finishes or is reset.
func clearGameState(gameID string) {
	gameStates.Lock()
	defer gameStates.Unlock()
	delete(gameStates.states, gameID)
	util.LogDebug("Cleared game state from memory", "game_id", gameID)
}

// newGameStateFromModel builds a fresh in-memory GameState hydrated from the
// persistent GameModel. This is the only place where the post-restart contract
// of "DB is the source of truth for table_cards / pending_attacks / last_defend_*"
// is materialised, so both reconnect paths share identical semantics.
func newGameStateFromModel(gameModel *db.GameModel) *GameState {
	pendingAttacks := make([]string, len(gameModel.PendingAttacks))
	copy(pendingAttacks, gameModel.PendingAttacks)

	attackCards := make(map[string]string, len(gameModel.TableCards))
	for k, v := range gameModel.TableCards {
		attackCards[k] = v
	}

	return &GameState{
		attackCards:      attackCards,
		pendingAttacks:   pendingAttacks,
		round:            gameModel.CurrentRound,
		lastDefendAttack: gameModel.LastDefendAttack,
		lastDefendCard:   gameModel.LastDefendCard,
	}
}

// ensureGameStateInitialized ensures that a GameState exists in memory for the given gameID.
// If it doesn't exist, it creates one hydrated from the database via newGameStateFromModel.
// If it already exists, in-memory state is authoritative. The caller must hold the game lock.
// Returns the GameState and whether it was newly created.
func ensureGameStateInitialized(gameID string, gameModel *db.GameModel) (*GameState, bool) {
	gameStates.Lock()
	defer gameStates.Unlock()

	gs, exists := gameStates.states[gameID]
	if !exists {
		gs = newGameStateFromModel(gameModel)
		gameStates.states[gameID] = gs
		return gs, true
	}

	return gs, false
}

// finishGame marks the game as finished and saves it together with player statistics in a single
// transaction, then drops the in-memory state. An empty loserID means a draw: statistics are unchanged.
//
// When several handlers finish the same game at once, only the first one succeeds; the others get
// db.ErrGameFinished and must not broadcast a result.
func finishGame(ctx context.Context, gameID string, gm *db.GameModel, loserID string) error {
	gm.Finished = true
	gm.WinnerID = loserID // In Durak, "winner" is actually the loser (durak)
	gm.CurrentPlayerID = ""
	gm.AttackerID = ""
	gm.DefenderID = ""
	gm.Phase = gameLogic.PhaseFinished
	snapshotGameState(gameID, gm)
	gm.PendingAttacks = []string{}

	var userIDs []string
	err := db.SaveGameWith(ctx, gm, func(tx *sql.Tx) error {
		if loserID == "" {
			return nil
		}
		playerIDs := make([]string, 0, len(gm.Players))
		for _, p := range gm.Players {
			playerIDs = append(playerIDs, p.ID)
		}
		var err error
		userIDs, err = auth.ApplyMatchResultTx(ctx, tx, playerIDs, loserID)
		return err
	})
	clearGameState(gameID) // on failure as well, see persistGame
	if err != nil {
		return err
	}

	for _, id := range userIDs {
		auth.InvalidateUserCache(id)
	}
	return nil
}
