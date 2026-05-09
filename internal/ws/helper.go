// Package ws helper functions for game state management and message sending.
package ws

import (
	"context"
	"sync"
	"time"

	"github.com/example/cardgame-backend/internal/auth"
	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/rating"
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

// broadcastGameStateIfActive loads the game and sends state only if it is still
// in progress. Used after delays (e.g. reconnect) so a finished game is not
// broadcast (and does not recreate in-memory game state).
func broadcastGameStateIfActive(ctx context.Context, playerID, gameID string) {
	if ctx.Err() != nil {
		return
	}
	g, err := db.LoadGame(ctx, gameID)
	if err != nil || g.Finished {
		return
	}
	broadcastGameState(ctx, playerID, gameID)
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

func findPlayerGame(ctx context.Context, playerID string) (*db.GameModel, string) {
	gameID, err := GetActiveGameForPlayer(ctx, playerID)
	if err != nil || gameID == "" {
		return nil, ""
	}

	gameState, err := db.LoadGame(ctx, gameID)
	if err != nil {
		util.LogError("Error loading game in findPlayerGame", err, "player_id", playerID, "game_id", gameID)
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
func persistGame(ctx context.Context, gameID string, gm *db.GameModel) error {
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

	return db.SaveGame(ctx, gm)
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
// If it already exists, in-memory state is treated as authoritative (it has been mutating
// since the last load) and only pending attacks are re-synced from the DB for backwards
// compatibility with the previous behaviour.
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

	gs.Lock()
	if len(gameModel.PendingAttacks) > 0 {
		gs.pendingAttacks = make([]string, len(gameModel.PendingAttacks))
		copy(gs.pendingAttacks, gameModel.PendingAttacks)
	}
	gs.Unlock()

	return gs, false
}

// updatePlayerStatistics updates win/loss statistics for all players in a game.
// loserID is the player who lost (gets a loss), all others get wins.
// Uses batched updates for better performance.
// For exactly two players, Elo rating deltas are applied from the pre-game ratings.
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

	ratingDeltas := make(map[string]int)
	if len(gameState.Players) == 2 {
		var winnerPID, loserPID string
		for _, p := range gameState.Players {
			if p.ID == loserID {
				loserPID = p.ID
			} else {
				winnerPID = p.ID
			}
		}
		winUID, wok := userIDMap[winnerPID]
		loseUID, lok := userIDMap[loserPID]
		if wok && lok {
			wUser, errW := auth.GetUserByIDCached(db.GetConn(), winUID)
			lUser, errL := auth.GetUserByIDCached(db.GetConn(), loseUID)
			if errW == nil && errL == nil {
				dw, dl := rating.DeltasAfterMatch(
					wUser.Rating, lUser.Rating,
					wUser.Wins+wUser.Losses,
					lUser.Wins+lUser.Losses,
				)
				ratingDeltas[winUID] = dw
				ratingDeltas[loseUID] = dl
			}
		}
	}

	// Build batched update map
	updates := make(map[string]auth.UserStatUpdate)
	for _, p := range gameState.Players {
		userID, exists := userIDMap[p.ID]
		if !exists {
			continue
		}

		rd := ratingDeltas[userID]
		if p.ID == loserID {
			updates[userID] = auth.UserStatUpdate{Wins: 0, Losses: 1, RatingDelta: rd}
		} else {
			updates[userID] = auth.UserStatUpdate{Wins: 1, Losses: 0, RatingDelta: rd}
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
				if d := ratingDeltas[userID]; d != 0 {
					if err := auth.ApplyRatingDelta(db.GetConn(), userID, d); err != nil {
						util.LogError("Error applying rating delta (fallback)", err, "player_id", p.ID, "user_id", userID)
					}
				}
			}
		}
	}
}
