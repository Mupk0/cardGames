// Package db provides database operations for the card game application.
// It handles all interactions with PostgreSQL including game state, players, lobby, and rounds.
package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"time"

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

// InitDB initializes the database connection pool with the provided DSN.
// It sets up connection pool limits and verifies connectivity with a ping.
// This function will terminate the program if connection fails.
func InitDB(dsn string) {
	var err error
	Conn, err = sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}

	// Configure connection pool
	Conn.SetMaxOpenConns(ConnectionPoolMaxOpen)
	Conn.SetMaxIdleConns(ConnectionPoolMaxIdle)
	Conn.SetConnMaxLifetime(ConnectionMaxLifetime)

	// Verify connection
	if err = Conn.Ping(); err != nil {
		log.Fatalf("db ping: %v", err)
	}
	log.Println("Connected to Postgres")
}

// PlayerModel represents a player in a game with their hand, score, and connection status.
// This model is used for game state persistence and is separate from the users table.
type PlayerModel struct {
	ID        string   // Player ID (same as user ID for authenticated users)
	Hand      []string // Cards currently in player's hand (e.g., ["AS", "10H", "KD"])
	Score     int      // Current score (number of rounds won)
	Connected bool     // Whether player is currently connected via WebSocket
}

// GameModel represents the complete state of a Durak game.
// It includes all players, current round, and game status.
type GameModel struct {
	ID              string         // Unique game identifier
	Players         []*PlayerModel // All players participating in the game
	MaxRounds       int            // Maximum number of rounds (not enforced, kept for compatibility)
	CurrentRound    int            // Current round number (0-indexed)
	CurrentPlayerID string         // ID of player whose turn it is (attacker)
	AttackerID      string         // ID of current attacker
	DefenderID      string         // ID of current defender
	Phase           string         // Game phase: "attack", "defend", "pickup"
	TrumpSuit       string         // Trump suit (S, H, D, or C)
	Deck            []string       // Remaining cards in the deck
	PendingAttacks  []string       // Cards selected by attacker but not yet committed to the board
	WinnerID        string         // ID of winner (empty if game not finished) - in Durak, this is the loser (durak)
	Finished        bool           // Whether the game has ended
}

// SaveGame saves or updates the complete game state including all players' hands and scores.
// It uses a transaction to ensure atomicity. If the game already exists, it updates it.
// This function also ensures players exist in the players table and links them to users.
func SaveGame(game *GameModel) error {
	tx, err := Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Set defaults for Durak fields if not set
	trumpSuit := game.TrumpSuit
	if trumpSuit == "" {
		trumpSuit = "S" // Default, will be set during game creation
	}
	phase := game.Phase
	if phase == "" {
		phase = "attack"
	}
	attackerID := game.AttackerID
	if attackerID == "" {
		attackerID = game.CurrentPlayerID
	}

	// Marshal deck to JSON
	deckJSON, err := json.Marshal(game.Deck)
	if err != nil {
		return fmt.Errorf("marshal deck: %w", err)
	}

	// Marshal pending attacks to JSON
	pendingAttacksJSON, err := json.Marshal(game.PendingAttacks)
	if err != nil {
		return fmt.Errorf("marshal pending attacks: %w", err)
	}

	_, err = tx.Exec(`
        INSERT INTO games (id, max_rounds, current_round, current_player, attacker_id, defender_id, phase, trump_suit, deck, pending_attacks, winner, finished)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
        ON CONFLICT (id) DO UPDATE SET
          max_rounds = EXCLUDED.max_rounds,
          current_round = EXCLUDED.current_round,
          current_player = EXCLUDED.current_player,
          attacker_id = EXCLUDED.attacker_id,
          defender_id = EXCLUDED.defender_id,
          phase = EXCLUDED.phase,
          trump_suit = EXCLUDED.trump_suit,
          deck = EXCLUDED.deck,
          pending_attacks = EXCLUDED.pending_attacks,
          winner = EXCLUDED.winner,
          finished = EXCLUDED.finished,
          updated_at = now()
    `, game.ID, game.MaxRounds, game.CurrentRound, game.CurrentPlayerID, attackerID, game.DefenderID, phase, trumpSuit, deckJSON, pendingAttacksJSON, game.WinnerID, game.Finished)
	if err != nil {
		return err
	}

	for _, p := range game.Players {
		handJSON, err := json.Marshal(p.Hand)
		if err != nil {
			return fmt.Errorf("marshal hand for player %s: %w", p.ID, err)
		}

		// Insert or update player, setting user_id to the same as id (since player ID = user ID for authenticated users)
		// This ensures the user_id column is set for statistics tracking
		_, err = tx.Exec(`
            INSERT INTO players (id, connected, user_id) VALUES ($1,$2,$3)
            ON CONFLICT (id) DO UPDATE SET 
                connected = EXCLUDED.connected,
                user_id = COALESCE(players.user_id, EXCLUDED.user_id)
        `, p.ID, p.Connected, p.ID)
		if err != nil {
			return fmt.Errorf("insert player %s: %w", p.ID, err)
		}

		_, err = tx.Exec(`
            INSERT INTO game_players (game_id, player_id, hand, score)
            VALUES ($1,$2,$3,$4)
            ON CONFLICT (game_id, player_id) DO UPDATE SET hand=$3, score=$4
        `, game.ID, p.ID, handJSON, p.Score)
		if err != nil {
			return fmt.Errorf("insert game_player %s: %w", p.ID, err)
		}
	}

	return tx.Commit()
}

// LoadGame retrieves a complete game state from the database by game ID.
// It loads the game metadata, all players, their hands, and scores.
// Returns an error if the game is not found or if there's a database error.
func LoadGame(gameID string) (*GameModel, error) {
	gm := &GameModel{ID: gameID}
	row := Conn.QueryRow(`
		SELECT max_rounds, current_round, current_player, attacker_id, defender_id, phase, trump_suit, deck, pending_attacks, winner, finished 
		FROM games WHERE id=$1`, gameID)
	
	var attackerID, defenderID, phase, trumpSuit sql.NullString
	var deckJSON, pendingAttacksJSON []byte
	if err := row.Scan(&gm.MaxRounds, &gm.CurrentRound, &gm.CurrentPlayerID, &attackerID, &defenderID, &phase, &trumpSuit, &deckJSON, &pendingAttacksJSON, &gm.WinnerID, &gm.Finished); err != nil {
		return nil, err
	}

	// Unmarshal deck
	if len(deckJSON) > 0 {
		if err := json.Unmarshal(deckJSON, &gm.Deck); err != nil {
			return nil, fmt.Errorf("unmarshal deck: %w", err)
		}
	} else {
		gm.Deck = []string{} // Default to empty deck
	}

	// Unmarshal pending attacks
	if len(pendingAttacksJSON) > 0 {
		if err := json.Unmarshal(pendingAttacksJSON, &gm.PendingAttacks); err != nil {
			return nil, fmt.Errorf("unmarshal pending attacks: %w", err)
		}
	} else {
		gm.PendingAttacks = []string{} // Default to empty pending attacks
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
		gm.Phase = phase.String
	} else {
		gm.Phase = "attack"
	}
	if trumpSuit.Valid {
		gm.TrumpSuit = trumpSuit.String
	}

	rows, err := Conn.Query(`SELECT player_id, hand, score FROM game_players WHERE game_id=$1`, gameID)
	if err != nil {
		return nil, fmt.Errorf("query game_players: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var pid string
		var handJSON []byte
		var score int
		if err := rows.Scan(&pid, &handJSON, &score); err != nil {
			return nil, fmt.Errorf("scan game_player: %w", err)
		}

		var hand []string
		if err := json.Unmarshal(handJSON, &hand); err != nil {
			return nil, fmt.Errorf("unmarshal hand for player %s: %w", pid, err)
		}

		gm.Players = append(gm.Players, &PlayerModel{ID: pid, Hand: hand, Score: score})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return gm, nil
}

// SaveRound saves the result of a completed round to the rounds table.
// This is used for game history and statistics.
// Parameters:
//   - gameID: The game this round belongs to
//   - round: The round number
//   - tableCards: Map of playerID -> card played in this round
//   - winner: The playerID who won this round
func SaveRound(gameID string, round int, tableCards map[string]string, winner string) error {
	b, err := json.Marshal(tableCards)
	if err != nil {
		return fmt.Errorf("marshal table_cards: %w", err)
	}

	_, err = Conn.Exec(`INSERT INTO rounds (game_id, round_number, table_cards, winner) VALUES ($1,$2,$3,$4)`, gameID, round, b, winner)
	if err != nil {
		return fmt.Errorf("insert round: %w", err)
	}

	return nil
}

// LobbyEntry represents a player's status in the lobby.
type LobbyEntry struct {
	PlayerID string // Player's unique identifier
	Ready    bool   // Whether player has marked themselves as ready
	Rounds   int    // Selected rounds (always 50, kept for backward compatibility)
}

const (
	// DefaultRounds is the fixed number of rounds for all games
	DefaultRounds = 50
)

// LobbyUpsert adds or updates a player's lobby entry.
// It first ensures the player exists in the players table, then updates their lobby status.
// The rounds parameter is kept for backward compatibility but is always set to DefaultRounds.
// This function sets the player's connected status to true.
func LobbyUpsert(playerID string, ready bool, rounds int) error {
	// Ensure rounds is set to default (for backward compatibility)
	if rounds <= 0 {
		rounds = DefaultRounds
	}

	// First ensure the player exists in the players table
	// Set user_id to the same as id (since player ID = user ID for authenticated users)
	_, err := Conn.Exec(`
        INSERT INTO players (id, connected, user_id, updated_at)
        VALUES ($1, true, $2, now())
        ON CONFLICT (id) DO UPDATE SET 
            connected = true, 
            user_id = COALESCE(players.user_id, EXCLUDED.user_id),
            updated_at = now()
    `, playerID, playerID)
	if err != nil {
		return fmt.Errorf("ensure player exists: %w", err)
	}

	// Now insert/update in lobby
	_, err = Conn.Exec(`
        INSERT INTO lobby (player_id, ready, selected_rounds, updated_at)
        VALUES ($1, $2, $3, now())
        ON CONFLICT (player_id) DO UPDATE SET ready=$2, selected_rounds=$3, updated_at=now()
    `, playerID, ready, rounds)
	if err != nil {
		return fmt.Errorf("upsert lobby: %w", err)
	}

	return nil
}

// LobbyList retrieves all players currently in the lobby with their ready status.
// Returns a slice of LobbyEntry sorted by database order.
func LobbyList() ([]LobbyEntry, error) {
	rows, err := Conn.Query(`SELECT player_id, ready, selected_rounds FROM lobby`)
	if err != nil {
		return nil, fmt.Errorf("query lobby: %w", err)
	}
	defer rows.Close()

	var res []LobbyEntry
	for rows.Next() {
		var e LobbyEntry
		if err := rows.Scan(&e.PlayerID, &e.Ready, &e.Rounds); err != nil {
			return nil, fmt.Errorf("scan lobby entry: %w", err)
		}
		res = append(res, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}

	return res, nil
}

// LobbyRemove removes a player from the lobby.
// This is called when a player leaves the lobby or joins a game.
func LobbyRemove(playerID string) error {
	_, err := Conn.Exec(`DELETE FROM lobby WHERE player_id=$1`, playerID)
	if err != nil {
		return fmt.Errorf("remove player from lobby: %w", err)
	}
	return nil
}

// ResetAllConnections sets all players' connected flag to false and clears the lobby
// This should be called on server startup to ensure a clean state
func ResetAllConnections() error {
	// Set all players' connected flag to false
	_, err := Conn.Exec(`UPDATE players SET connected = false, updated_at = now()`)
	if err != nil {
		return fmt.Errorf("failed to reset connected flags: %w", err)
	}

	// Clear the lobby
	_, err = Conn.Exec(`DELETE FROM lobby`)
	if err != nil {
		return fmt.Errorf("failed to clear lobby: %w", err)
	}

	log.Println("✅ Reset all player connections and cleared lobby")
	return nil
}
