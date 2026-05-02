// Package db provides database operations for the card game application.
// It handles all interactions with PostgresSQL including game state, players, and lobby.
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/example/cardgame-backend/internal/util"
	_ "github.com/lib/pq"
)

const (
	// ConnectionPoolMaxOpen is the maximum number of open connections to the database
	ConnectionPoolMaxOpen = 25
	// ConnectionPoolMaxIdle is the maximum number of idle connections in the pool
	ConnectionPoolMaxIdle = 5
	// ConnectionMaxLifetime is the maximum amount of time a connection may be reused (5 minutes)
	ConnectionMaxLifetime = 5 * time.Minute
)

// Conn is the global database connection pool
var Conn *sql.DB

// GetConn returns the global database connection pool.
// This is a getter function to avoid direct access to the Conn variable from other packages.
func GetConn() *sql.DB {
	return Conn
}

// InitDB initializes the database connection pool with the provided DSN.
// It sets up connection pool limits and verifies connectivity with a ping.
// This function will terminate the program if connection fails.
func InitDB(dsn string) {
	var err error
	Conn, err = sql.Open("postgres", dsn)
	if err != nil {
		util.LogError("Failed to open database connection", err)
		os.Exit(1)
	}

	// Configure connection pool
	Conn.SetMaxOpenConns(ConnectionPoolMaxOpen)
	Conn.SetMaxIdleConns(ConnectionPoolMaxIdle)
	Conn.SetConnMaxLifetime(ConnectionMaxLifetime)

	// Verify connection
	if err = Conn.Ping(); err != nil {
		util.LogError("Failed to ping database", err)
		os.Exit(1)
	}
	util.LogInfo("Database connection established",
		"max_open_connections", ConnectionPoolMaxOpen,
		"max_idle_connections", ConnectionPoolMaxIdle,
		"conn_max_lifetime", ConnectionMaxLifetime,
	)
}

// PlayerModel represents a player in a game with their hand and connection status.
// This model is used for game state persistence and is separate from the users table.
type PlayerModel struct {
	ID        string   // Player ID (same as user ID for authenticated users)
	Hand      []string // Cards currently in player's hand (e.g., ["AS", "10H", "KD"])
	Connected bool     // Whether player is currently connected via WebSocket
}

// GameModel represents the complete state of a Durak game.
// It includes all players, current round, and game status.
type GameModel struct {
	ID              string              // Unique game identifier
	Players         []*PlayerModel      // All players participating in the game
	CurrentRound    int                 // Current round number (0-indexed)
	CurrentPlayerID string              // ID of player whose turn it is (attacker)
	AttackerID      string              // ID of current attacker
	DefenderID      string              // ID of current defender
	Phase           gameLogic.GamePhase // Game phase: attack, defend, pickup, or finished
	TrumpCard       string              // Trump card (the last card in the deck, e.g., "AS") - suit can be derived from this
	Deck            []string            // Remaining cards in the deck (includes trump card as last card)
	PendingAttacks  []string            // Cards selected by attacker but not yet committed to the board
	DiscardedCards  []string            // Cards that have been successfully defended and removed from play
	WinnerID        string              // ID of winner (empty if game not finished) - in Durak, this is the loser (durak)
	Finished        bool                // Whether the game has ended
	StartTime       time.Time           // When the game started (from created_at)
	TurnStartTime   time.Time           // When the current player's turn started (UTC)
}

// validateGameModelForPersistence checks game ID, player UUIDs, and card strings before save/load.
func validateGameModelForPersistence(g *GameModel) error {
	if g == nil {
		return fmt.Errorf("game is nil")
	}
	if err := util.ValidateGameID(g.ID); err != nil {
		return fmt.Errorf("id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.CurrentPlayerID); err != nil {
		return fmt.Errorf("current_player_id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.AttackerID); err != nil {
		return fmt.Errorf("attacker_id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.DefenderID); err != nil {
		return fmt.Errorf("defender_id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.WinnerID); err != nil {
		return fmt.Errorf("winner_id: %w", err)
	}
	if g.TrumpCard != "" {
		if err := util.ValidateCard(g.TrumpCard); err != nil {
			return fmt.Errorf("trump_card: %w", err)
		}
	}
	if err := util.ValidateCards(g.Deck); err != nil {
		return fmt.Errorf("deck: %w", err)
	}
	if err := util.ValidateCards(g.PendingAttacks); err != nil {
		return fmt.Errorf("pending_attacks: %w", err)
	}
	if err := util.ValidateCards(g.DiscardedCards); err != nil {
		return fmt.Errorf("discarded_cards: %w", err)
	}
	for i, p := range g.Players {
		if err := util.ValidatePlayerID(p.ID); err != nil {
			return fmt.Errorf("player[%d] id: %w", i, err)
		}
		if err := util.ValidateCards(p.Hand); err != nil {
			return fmt.Errorf("player[%d] hand: %w", i, err)
		}
	}
	return nil
}

// SaveGame saves or updates the complete game state including all players' hands.
// It uses a transaction to ensure atomicity. If the game already exists, it updates it.
// This function also ensures players exist in the players table and links them to users.
func SaveGame(ctx context.Context, game *GameModel) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}

	if err := validateGameModelForPersistence(game); err != nil {
		return fmt.Errorf("save game: validation failed: %w", err)
	}

	tx, err := BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save game: begin transaction (gameID=%s): %w", game.ID, err)
	}
	defer tx.Rollback()

	// Trump suit is no longer stored - only trump_card is stored
	phase := game.Phase
	if phase == "" {
		phase = gameLogic.PhaseAttack
	}
	phaseStr := phase.String()
	attackerID := game.AttackerID
	if attackerID == "" {
		attackerID = game.CurrentPlayerID
	}

	// Marshal game arrays to JSON using optimized serialization
	deckJSON, pendingAttacksJSON, discardedCardsJSON, err := marshalGameArrays(
		game.Deck,
		game.PendingAttacks,
		game.DiscardedCards,
	)
	if err != nil {
		return fmt.Errorf("save game: marshal game arrays (gameID=%s): %w", game.ID, err)
	}

	// Use StartTime if set, otherwise use current UTC time for created_at
	var createdAtTime time.Time
	if !game.StartTime.IsZero() {
		createdAtTime = game.StartTime.UTC()
	} else {
		createdAtTime = time.Now().UTC()
	}

	// Handle turn_start_time (can be zero time)
	// Use sql.NullTime for proper NULL handling in database
	var turnStartTime sql.NullTime
	if !game.TurnStartTime.IsZero() {
		turnStartTime = sql.NullTime{
			Time:  game.TurnStartTime.UTC(),
			Valid: true,
		}
	} else {
		turnStartTime = sql.NullTime{Valid: false}
	}

	trumpCard := game.TrumpCard
	if trumpCard == "" && len(game.Deck) > 0 {
		// If trump card is not set but deck exists, use last card as trump
		trumpCard = game.Deck[len(game.Deck)-1]
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO games (id, current_round, current_player, attacker_id, defender_id, phase, trump_card, deck, pending_attacks, discarded_cards, winner, finished, created_at, turn_start_time)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
        ON CONFLICT (id) DO UPDATE SET
          current_round = EXCLUDED.current_round,
          current_player = EXCLUDED.current_player,
          attacker_id = EXCLUDED.attacker_id,
          defender_id = EXCLUDED.defender_id,
          phase = EXCLUDED.phase,
          trump_card = EXCLUDED.trump_card,
          deck = EXCLUDED.deck,
          pending_attacks = EXCLUDED.pending_attacks,
          discarded_cards = EXCLUDED.discarded_cards,
          winner = EXCLUDED.winner,
          finished = EXCLUDED.finished,
          turn_start_time = EXCLUDED.turn_start_time,
          updated_at = now()
    `, game.ID, game.CurrentRound, game.CurrentPlayerID, attackerID, game.DefenderID, phaseStr, trumpCard, deckJSON, pendingAttacksJSON, discardedCardsJSON, game.WinnerID, game.Finished, createdAtTime, turnStartTime)
	if err != nil {
		return fmt.Errorf("save game: insert/update game (gameID=%s): %w", game.ID, err)
	}

	// Batch insert/update players and game_players for better performance
	// Prepare data for batch operations
	type playerData struct {
		id        string
		connected bool
		handJSON  []byte
	}
	playerDataList := make([]playerData, 0, len(game.Players))

	for _, p := range game.Players {
		handJSON, err := marshalHand(p.Hand)
		if err != nil {
			return fmt.Errorf("save game: marshal hand (gameID=%s, playerID=%s): %w", game.ID, p.ID, err)
		}
		playerDataList = append(playerDataList, playerData{
			id:        p.ID,
			connected: p.Connected,
			handJSON:  handJSON,
		})
	}

	// Batch insert/update players using VALUES clause
	if len(playerDataList) > 0 {
		// Build VALUES clause for players
		playerValues := make([]string, 0, len(playerDataList))
		playerArgs := make([]interface{}, 0, len(playerDataList)*3)
		argIndex := 1

		for _, pd := range playerDataList {
			playerValues = append(playerValues, fmt.Sprintf("($%d, $%d, $%d)", argIndex, argIndex+1, argIndex+2))
			playerArgs = append(playerArgs, pd.id, pd.connected, pd.id)
			argIndex += 3
		}

		playerQuery := fmt.Sprintf(`
            INSERT INTO players (id, connected, user_id) VALUES %s
            ON CONFLICT (id) DO UPDATE SET 
                connected = EXCLUDED.connected,
                user_id = COALESCE(players.user_id, EXCLUDED.user_id),
                updated_at = now()
        `, joinStrings(playerValues, ", "))

		_, err = tx.ExecContext(ctx, playerQuery, playerArgs...)
		if err != nil {
			return fmt.Errorf("save game: batch insert players (gameID=%s): %w", game.ID, err)
		}

		// Build VALUES clause for game_players
		gpValues := make([]string, 0, len(playerDataList))
		gpArgs := make([]interface{}, 0, len(playerDataList)*3)
		argIndex = 1

		for _, pd := range playerDataList {
			gpValues = append(gpValues, fmt.Sprintf("($%d, $%d, $%d)", argIndex, argIndex+1, argIndex+2))
			gpArgs = append(gpArgs, game.ID, pd.id, pd.handJSON)
			argIndex += 3
		}

		gpQuery := fmt.Sprintf(`
            INSERT INTO game_players (game_id, player_id, hand) VALUES %s
            ON CONFLICT (game_id, player_id) DO UPDATE SET hand=EXCLUDED.hand
        `, joinStrings(gpValues, ", "))

		_, err = tx.ExecContext(ctx, gpQuery, gpArgs...)
		if err != nil {
			return fmt.Errorf("save game: batch insert game_players (gameID=%s): %w", game.ID, err)
		}
	}

	return tx.Commit()
}

// LoadGame retrieves a complete game state from the database by game ID.
// It loads the game metadata, all players, and their hands.
// Returns an error if the game is not found or if there's a database error.
func LoadGame(ctx context.Context, gameID string) (*GameModel, error) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}

	if err := util.ValidateGameID(gameID); err != nil {
		return nil, fmt.Errorf("load game: %w", err)
	}

	gm := &GameModel{ID: gameID}
	row := QueryRowContext(ctx, `
		SELECT current_round, current_player, attacker_id, defender_id, phase, trump_card, deck, pending_attacks, discarded_cards, winner, finished, created_at, turn_start_time
		FROM games WHERE id=$1`, gameID)

	var attackerID, defenderID, phase, trumpCard sql.NullString
	var deckJSON, pendingAttacksJSON, discardedCardsJSON []byte
	var startTime, turnStartTime sql.NullTime
	if err := row.Scan(&gm.CurrentRound, &gm.CurrentPlayerID, &attackerID, &defenderID, &phase, &trumpCard, &deckJSON, &pendingAttacksJSON, &discardedCardsJSON, &gm.WinnerID, &gm.Finished, &startTime, &turnStartTime); err != nil {
		return nil, fmt.Errorf("load game: scan game row (gameID=%s): %w", gameID, err)
	}

	// Set start time from created_at (ensure UTC timezone)
	if startTime.Valid {
		gm.StartTime = startTime.Time.UTC()
	} else {
		// Fallback to current UTC time if created_at is not available (shouldn't happen)
		gm.StartTime = time.Now().UTC()
	}

	// Set turn start time from turn_start_time (ensure UTC timezone)
	if turnStartTime.Valid {
		gm.TurnStartTime = turnStartTime.Time.UTC()
	} else {
		gm.TurnStartTime = time.Time{} // Zero time if not set
	}

	// Unmarshal deck
	if len(deckJSON) > 0 {
		if err := json.Unmarshal(deckJSON, &gm.Deck); err != nil {
			return nil, fmt.Errorf("load game: unmarshal deck (gameID=%s): %w", gameID, err)
		}
	} else {
		gm.Deck = []string{} // Default to empty deck
	}

	// Unmarshal pending attacks
	if len(pendingAttacksJSON) > 0 {
		if err := json.Unmarshal(pendingAttacksJSON, &gm.PendingAttacks); err != nil {
			return nil, fmt.Errorf("load game: unmarshal pending attacks (gameID=%s): %w", gameID, err)
		}
	} else {
		gm.PendingAttacks = []string{} // Default to empty pending attacks
	}

	// Unmarshal discarded cards
	if len(discardedCardsJSON) > 0 {
		if err := json.Unmarshal(discardedCardsJSON, &gm.DiscardedCards); err != nil {
			return nil, fmt.Errorf("load game: unmarshal discarded cards (gameID=%s): %w", gameID, err)
		}
	} else {
		gm.DiscardedCards = []string{} // Default to empty discarded cards
	}

	if attackerID.Valid {
		gm.AttackerID = attackerID.String
	} else {
		gm.AttackerID = gm.CurrentPlayerID
	}
	if defenderID.Valid {
		gm.DefenderID = defenderID.String
	}
	if phase.Valid {
		gm.Phase = gameLogic.ParseGamePhase(phase.String)
	} else {
		gm.Phase = gameLogic.PhaseAttack
	}
	if trumpCard.Valid {
		gm.TrumpCard = trumpCard.String
	} else if len(gm.Deck) > 0 {
		// Fallback: use last card in deck as trump card if not set in database
		gm.TrumpCard = gm.Deck[len(gm.Deck)-1]
	}
	// TrumpSuit is no longer stored - derive from TrumpCard when needed

	// Load players from game_players table and join with players table to get connected status
	rows, err := QueryContext(ctx, `
		SELECT gp.player_id, gp.hand, COALESCE(p.connected, false) as connected
		FROM game_players gp
		LEFT JOIN players p ON gp.player_id = p.id
		WHERE gp.game_id=$1`, gameID)
	if err != nil {
		return nil, fmt.Errorf("load game: query game_players (gameID=%s): %w", gameID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var pid string
		var handJSON []byte
		var connected bool
		if err := rows.Scan(&pid, &handJSON, &connected); err != nil {
			return nil, fmt.Errorf("load game: scan game_player (gameID=%s, playerID=%s): %w", gameID, pid, err)
		}

		var hand []string
		if err := json.Unmarshal(handJSON, &hand); err != nil {
			return nil, fmt.Errorf("load game: unmarshal hand (gameID=%s, playerID=%s): %w", gameID, pid, err)
		}

		gm.Players = append(gm.Players, &PlayerModel{
			ID:        pid,
			Hand:      hand,
			Connected: connected,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load game: rows error (gameID=%s): %w", gameID, err)
	}

	if err := validateGameModelForPersistence(gm); err != nil {
		return nil, fmt.Errorf("load game: persisted state invalid (gameID=%s): %w", gameID, err)
	}

	return gm, nil
}

// LobbyEntry represents a player's status in the lobby.
type LobbyEntry struct {
	PlayerID string // Player's unique identifier
	Ready    bool   // Whether player has marked themselves as ready
}

// LobbyUpsert adds or updates a player's lobby entry.
// It first ensures the player exists in the players table, then updates their lobby status.
// This function sets the player's connected status to true.
// The playerID should be a valid user_id that exists in the users table.
func LobbyUpsert(ctx context.Context, playerID string, ready bool) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}

	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("lobby upsert: %w", err)
	}

	// First verify that the user exists in the users table
	// This prevents foreign key constraint violations
	var userExists bool
	err := QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, playerID).Scan(&userExists)
	if err != nil {
		return fmt.Errorf("lobby upsert: check user exists (playerID=%s): %w", playerID, err)
	}
	if !userExists {
		return fmt.Errorf("lobby upsert: user does not exist (playerID=%s): user must be registered before joining lobby", playerID)
	}

	// Now ensure the player exists in the players table
	// Set user_id to the same as id (since player ID = user ID for authenticated users)
	// Only update user_id if it's currently NULL (preserve existing user_id if set)
	_, err = ExecContext(ctx, `
        INSERT INTO players (id, connected, user_id, updated_at)
        VALUES ($1, true, $2, now())
        ON CONFLICT (id) DO UPDATE SET 
            connected = true, 
            user_id = COALESCE(players.user_id, EXCLUDED.user_id),
            updated_at = now()
    `, playerID, playerID)
	if err != nil {
		return fmt.Errorf("lobby upsert: ensure player exists (playerID=%s): %w", playerID, err)
	}

	// Now insert/update in lobby
	_, err = ExecContext(ctx, `
        INSERT INTO lobby (player_id, ready, updated_at)
        VALUES ($1, $2, now())
        ON CONFLICT (player_id) DO UPDATE SET ready=$2, updated_at=now()
    `, playerID, ready)
	if err != nil {
		return fmt.Errorf("lobby upsert: upsert lobby entry (playerID=%s, ready=%v): %w", playerID, ready, err)
	}

	return nil
}

// LobbyList retrieves all players currently in the lobby with their ready status.
// Returns a slice of LobbyEntry sorted by database order.
func LobbyList(ctx context.Context) ([]LobbyEntry, error) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}

	rows, err := QueryContext(ctx, `SELECT player_id, ready FROM lobby`)
	if err != nil {
		return nil, fmt.Errorf("lobby list: query lobby: %w", err)
	}
	defer rows.Close()

	var res []LobbyEntry
	for rows.Next() {
		var e LobbyEntry
		if err := rows.Scan(&e.PlayerID, &e.Ready); err != nil {
			return nil, fmt.Errorf("lobby list: scan lobby entry: %w", err)
		}
		res = append(res, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lobby list: rows error: %w", err)
	}

	return res, nil
}

// LobbyRemove removes a player from the lobby.
// This is called when a player leaves the lobby or joins a game.
func LobbyRemove(ctx context.Context, playerID string) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}

	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("lobby remove: %w", err)
	}

	_, err := ExecContext(ctx, `DELETE FROM lobby WHERE player_id=$1`, playerID)
	if err != nil {
		return fmt.Errorf("lobby remove: remove player from lobby (playerID=%s): %w", playerID, err)
	}
	return nil
}

// ResetAllConnections sets all players' connected flag to false and clears the lobby
// This should be called on server startup to ensure a clean state
func ResetAllConnections() error {
	ctx, cancel := WithTimeout()
	defer cancel()

	// Set all players' connected flag to false
	_, err := ExecContext(ctx, `UPDATE players SET connected = false, updated_at = now()`)
	if err != nil {
		return fmt.Errorf("reset all connections: reset connected flags: %w", err)
	}

	// Clear the lobby
	_, err = ExecContext(ctx, `DELETE FROM lobby`)
	if err != nil {
		return fmt.Errorf("reset all connections: clear lobby: %w", err)
	}

	util.LogInfo("Reset all player connections and cleared lobby")
	return nil
}

// UpdatePlayerConnected updates the connected status of a player in the database.
func UpdatePlayerConnected(ctx context.Context, playerID string, connected bool) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}
	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("update player connected: %w", err)
	}
	_, err := ExecContext(ctx, `
		UPDATE players 
		SET connected = $1, updated_at = now()
		WHERE id = $2
	`, connected, playerID)
	if err != nil {
		return fmt.Errorf("update player connected (playerID=%s, connected=%v): %w", playerID, connected, err)
	}
	return nil
}

// joinStrings joins a slice of strings with a separator.
// This is a helper function for building SQL VALUES clauses.
func joinStrings(inputStrings []string, sep string) string {
	return strings.Join(inputStrings, sep)
}

// GetActiveGameForPlayer finds an active (non-finished) game for a given player.
// Returns the game ID if found, empty string if no active game exists.
func GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}
	if err := util.ValidatePlayerID(playerID); err != nil {
		return "", fmt.Errorf("get active game for player: %w", err)
	}
	// Query database to find active game for player
	rows, err := QueryContext(ctx, `
		SELECT game_id FROM game_players 
		WHERE player_id = $1 
		AND game_id IN (SELECT id FROM games WHERE finished = false)
		LIMIT 1
	`, playerID)
	if err != nil {
		return "", fmt.Errorf("get active game for player: query (playerID=%s): %w", playerID, err)
	}
	defer rows.Close()

	if !rows.Next() {
		return "", nil // No active game
	}

	var gameID string
	if err := rows.Scan(&gameID); err != nil {
		return "", fmt.Errorf("get active game for player: scan game ID (playerID=%s): %w", playerID, err)
	}

	if err := util.ValidateGameID(gameID); err != nil {
		return "", fmt.Errorf("get active game for player: invalid game id in database: %w", err)
	}

	return gameID, nil
}

// GetActiveGames returns all active (non-finished) game IDs from the database.
func GetActiveGames() ([]string, error) {
	ctx, cancel := WithTimeout()
	defer cancel()

	rows, err := QueryContext(ctx, `
		SELECT id FROM games WHERE finished = false
	`)
	if err != nil {
		return nil, fmt.Errorf("get active games: query: %w", err)
	}
	defer rows.Close()

	var gameIDs []string
	for rows.Next() {
		var gameID string
		if err := rows.Scan(&gameID); err != nil {
			return nil, fmt.Errorf("get active games: scan game ID: %w", err)
		}
		if err := util.ValidateGameID(gameID); err != nil {
			return nil, fmt.Errorf("get active games: invalid game id %q: %w", gameID, err)
		}
		gameIDs = append(gameIDs, gameID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get active games: rows error: %w", err)
	}

	return gameIDs, nil
}

// RemovePlayerFromGame removes a player from a specific game in the game_players table.
// This is typically called when a player disconnects from a finished game.
func RemovePlayerFromGame(ctx context.Context, playerID, gameID string) error {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = WithTimeout()
		defer cancel()
	}
	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("remove player from game: %w", err)
	}
	if err := util.ValidateGameID(gameID); err != nil {
		return fmt.Errorf("remove player from game: %w", err)
	}
	_, err := ExecContext(ctx, `DELETE FROM game_players WHERE player_id = $1 AND game_id = $2`, playerID, gameID)
	if err != nil {
		return fmt.Errorf("remove player from game (playerID=%s, gameID=%s): %w", playerID, gameID, err)
	}
	return nil
}
