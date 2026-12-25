// Package db provides database operations for the card game application.
// It handles all interactions with PostgresSQL including game state, players, and lobby.
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	gameLogic "github.com/Mupk0/cardsGo/internal/game"
	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/XSAM/otelsql"
	"github.com/lib/pq"
	"go.opentelemetry.io/otel/trace"
)

// Options configures the connection pool and queries.
type Options struct {
	MaxOpenConns    int
	MaxIdleConns    int           // a connection above this number is closed after use, and opening one again is slow
	ConnMaxLifetime time.Duration // 0 = connections are reused forever
	QueryTimeout    time.Duration // 0 = 10 seconds
}

// connMaxIdleTime returns connections that were only needed during a peak.
const connMaxIdleTime = 5 * time.Minute

// DB executes the queries of games and the lobby.
type DB struct {
	conn         *sql.DB
	queryTimeout time.Duration
	stmts        map[string]*sql.Stmt // prepared statements by their SQL; not changed after Open
	lobby        lobbyCache
}

// New returns a DB that uses an open connection pool. Queries are not prepared in advance.
func New(conn *sql.DB, queryTimeout time.Duration) *DB {
	if queryTimeout <= 0 {
		queryTimeout = 10 * time.Second
	}
	return &DB{conn: conn, queryTimeout: queryTimeout}
}

// Open connects to PostgreSQL, checks the connection and prepares frequent queries.
func Open(ctx context.Context, dsn string, opts Options) (*DB, error) {
	conn, err := otelsql.Open("postgres", dsn, otelsql.WithSpanOptions(otelsql.SpanOptions{
		// Background polling would create a trace every second: trace only queries of a player's action.
		SpanFilter: func(ctx context.Context, _ otelsql.Method, _ string, _ []driver.NamedValue) bool {
			return trace.SpanContextFromContext(ctx).IsValid()
		},
		OmitConnResetSession: true,
		OmitRows:             true,
		DisableErrSkip:       true,
	}))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	conn.SetMaxOpenConns(opts.MaxOpenConns)
	conn.SetMaxIdleConns(opts.MaxIdleConns)
	conn.SetConnMaxLifetime(opts.ConnMaxLifetime)
	conn.SetConnMaxIdleTime(connMaxIdleTime)

	d := New(conn, opts.QueryTimeout)
	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := d.prepareStatements(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return d, nil
}

// Conn returns the connection pool, for queries of other packages.
func (d *DB) Conn() *sql.DB { return d.conn }

// Close closes prepared statements and the pool.
func (d *DB) Close() error {
	d.closeStatements()
	return d.conn.Close()
}

// WithTimeout limits the time of queries that belong to ctx.
func (d *DB) WithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d.queryTimeout)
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
	ID               string              // Unique game identifier
	Players          []*PlayerModel      // All players participating in the game
	CurrentRound     int                 // Current round number (0-indexed)
	CurrentPlayerID  string              // ID of player whose turn it is (attacker)
	AttackerID       string              // ID of current attacker
	DefenderID       string              // ID of current defender
	Phase            gameLogic.GamePhase // Game phase: attack, defend, pickup, or finished
	TrumpCard        string              // Trump card (the last card in the deck, e.g., "AS") - suit can be derived from this
	Deck             []string            // Remaining cards in the deck (includes trump card as last card)
	PendingAttacks   []string            // Cards selected by attacker but not yet committed to the board
	DiscardedCards   []string            // Cards that have been successfully defended and removed from play
	TableCards       map[string]string   // Committed table cards: attacker card -> defender card ("" if not yet defended)
	LastDefendAttack string              // Last attack card that was defended (empty after pile cleared)
	LastDefendCard   string              // Last card used to defend (empty after pile cleared)
	WinnerID         string              // ID of winner (empty if game not finished) - in Durak, this is the loser (durak)
	Finished         bool                // Whether the game has ended
	FinishReason     string              // Why the game has ended (empty if it is not finished or the reason is unknown)
	StartTime        time.Time           // When the game started (from created_at)
	TurnStartTime    time.Time           // When the current player's turn started (UTC)
}

// validateGameModelForPersistence checks game ID, player UUIDs, and card strings before save/load.
func validateGameModelForPersistence(g *GameModel) error {
	if g == nil {
		return fmt.Errorf("game is nil")
	}
	if err := util.ValidateGameID(g.ID); err != nil {
		return fmt.Errorf("game id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.CurrentPlayerID); err != nil {
		return fmt.Errorf("current player id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.AttackerID); err != nil {
		return fmt.Errorf("attacker id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.DefenderID); err != nil {
		return fmt.Errorf("defender id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.WinnerID); err != nil {
		return fmt.Errorf("winner id: %w", err)
	}
	if g.TrumpCard != "" {
		if err := util.ValidateCard(g.TrumpCard); err != nil {
			return fmt.Errorf("trump card: %w", err)
		}
	}
	if err := util.ValidateCards(g.Deck); err != nil {
		return fmt.Errorf("deck: %w", err)
	}
	if err := util.ValidateCards(g.PendingAttacks); err != nil {
		return fmt.Errorf("pending attacks: %w", err)
	}
	if err := util.ValidateCards(g.DiscardedCards); err != nil {
		return fmt.Errorf("discarded cards: %w", err)
	}
	for attack, defend := range g.TableCards {
		if err := util.ValidateCard(attack); err != nil {
			return fmt.Errorf("table cards: attack key: %w", err)
		}
		if defend != "" {
			if err := util.ValidateCard(defend); err != nil {
				return fmt.Errorf("table cards: defend value for %s: %w", attack, err)
			}
		}
	}
	if g.LastDefendAttack != "" {
		if err := util.ValidateCard(g.LastDefendAttack); err != nil {
			return fmt.Errorf("last defend attack: %w", err)
		}
	}
	if g.LastDefendCard != "" {
		if err := util.ValidateCard(g.LastDefendCard); err != nil {
			return fmt.Errorf("last defend card: %w", err)
		}
	}
	for i, p := range g.Players {
		if err := util.ValidatePlayerID(p.ID); err != nil {
			return fmt.Errorf("player #%d id: %w", i+1, err)
		}
		if err := util.ValidateCards(p.Hand); err != nil {
			return fmt.Errorf("player #%d hand: %w", i+1, err)
		}
	}
	return nil
}

// ErrGameFinished is returned when saving a game that is already finished in the database.
var ErrGameFinished = errors.New("game is already finished")

// CreateGame saves a new game together with rows for its players, who must be registered users.
func (d *DB) CreateGame(ctx context.Context, game *GameModel) error {
	return d.saveGame(ctx, game, true, nil)
}

// SaveGame updates the complete state of a game, including all players' hands, in one transaction.
// A finished game is immutable: saving over it returns ErrGameFinished and changes nothing. The same
// error is returned for a game that does not exist.
func (d *DB) SaveGame(ctx context.Context, game *GameModel) error {
	return d.saveGame(ctx, game, false, nil)
}

// SaveGameWith is SaveGame with an extra step that runs in the same transaction after the game is
// written. If inTx fails, the game is not saved either.
func (d *DB) SaveGameWith(ctx context.Context, game *GameModel, inTx func(tx *sql.Tx) error) error {
	return d.saveGame(ctx, game, false, inTx)
}

func (d *DB) saveGame(ctx context.Context, game *GameModel, create bool, inTx func(tx *sql.Tx) error) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if err := validateGameModelForPersistence(game); err != nil {
		return fmt.Errorf("cannot save game: %w", err)
	}

	tx, err := d.conn.BeginTx(ctx, nil)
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

	tableCardsJSON, err := marshalTableCards(game.TableCards)
	if err != nil {
		return fmt.Errorf("save game: marshal table cards (gameID=%s): %w", game.ID, err)
	}

	var lastDefendAttack, lastDefendCard sql.NullString
	if game.LastDefendAttack != "" {
		lastDefendAttack = sql.NullString{String: game.LastDefendAttack, Valid: true}
	}
	if game.LastDefendCard != "" {
		lastDefendCard = sql.NullString{String: game.LastDefendCard, Valid: true}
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

	query := sqlUpdateGame
	args := []any{game.ID, game.CurrentRound, game.CurrentPlayerID, attackerID, game.DefenderID, phaseStr, trumpCard, deckJSON, pendingAttacksJSON, discardedCardsJSON, tableCardsJSON, lastDefendAttack, lastDefendCard, game.WinnerID, game.Finished, turnStartTime}
	if create {
		query = sqlInsertGame
		args = append(args, createdAtTime)
	} else {
		args = append(args, game.FinishReason)
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("save game: write game (gameID=%s): %w", game.ID, err)
	}
	// No row is written when a concurrent handler has already finished the game.
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("save game: rows affected (gameID=%s): %w", game.ID, err)
	} else if n == 0 {
		return fmt.Errorf("save game (gameID=%s): %w", game.ID, ErrGameFinished)
	}

	var players, hands []string
	var playerArgs, handArgs []any
	for i, p := range game.Players {
		handJSON, err := marshalHand(p.Hand)
		if err != nil {
			return fmt.Errorf("save game: marshal hand (gameID=%s, playerID=%s): %w", game.ID, p.ID, err)
		}
		n := i * 3
		players = append(players, fmt.Sprintf("($%d, $%d, $%d)", n+1, n+2, n+3))
		playerArgs = append(playerArgs, p.ID, p.Connected, p.ID)
		hands = append(hands, fmt.Sprintf("($%d, $%d, $%d)", n+1, n+2, n+3))
		handArgs = append(handArgs, game.ID, p.ID, handJSON)
	}
	if create && len(players) > 0 {
		// The connected flag of a known player is maintained by UpdatePlayerConnected.
		_, err = tx.ExecContext(ctx, `INSERT INTO players (id, connected, user_id) VALUES `+strings.Join(players, ", ")+
			` ON CONFLICT (id) DO NOTHING`, playerArgs...)
		if err != nil {
			return fmt.Errorf("save game: insert players (gameID=%s): %w", game.ID, err)
		}
	}
	if len(hands) > 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO game_players (game_id, player_id, hand) VALUES `+strings.Join(hands, ", ")+
			` ON CONFLICT (game_id, player_id) DO UPDATE SET hand = EXCLUDED.hand`, handArgs...)
		if err != nil {
			return fmt.Errorf("save game: write hands (gameID=%s): %w", game.ID, err)
		}
	}

	if inTx != nil {
		if err := inTx(tx); err != nil {
			return fmt.Errorf("save game: extra step (gameID=%s): %w", game.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save game: commit (gameID=%s): %w", game.ID, err)
	}
	return nil
}

// LoadGame retrieves a complete game state from the database by game ID.
// It loads the game metadata, all players, and their hands.
// Returns an error if the game is not found or if there's a database error.
func (d *DB) LoadGame(ctx context.Context, gameID string) (*GameModel, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if err := util.ValidateGameID(gameID); err != nil {
		return nil, fmt.Errorf("load game: %w", err)
	}

	gm := &GameModel{ID: gameID}
	row := d.queryRow(ctx, sqlLoadGame, gameID)

	var attackerID, defenderID, phase, trumpCard, lastDefendAttack, lastDefendCard sql.NullString
	var deckJSON, pendingAttacksJSON, discardedCardsJSON, tableCardsJSON, playersJSON []byte
	var startTime, turnStartTime sql.NullTime
	if err := row.Scan(&gm.CurrentRound, &gm.CurrentPlayerID, &attackerID, &defenderID, &phase, &trumpCard, &deckJSON, &pendingAttacksJSON, &discardedCardsJSON, &tableCardsJSON, &lastDefendAttack, &lastDefendCard, &gm.WinnerID, &gm.Finished, &gm.FinishReason, &startTime, &turnStartTime, &playersJSON); err != nil {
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

	// Unmarshal table cards (committed attacker -> defender pairs)
	gm.TableCards = make(map[string]string)
	if len(tableCardsJSON) > 0 {
		if err := json.Unmarshal(tableCardsJSON, &gm.TableCards); err != nil {
			return nil, fmt.Errorf("load game: unmarshal table cards (gameID=%s): %w", gameID, err)
		}
	}

	if lastDefendAttack.Valid {
		gm.LastDefendAttack = lastDefendAttack.String
	}
	if lastDefendCard.Valid {
		gm.LastDefendCard = lastDefendCard.String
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

	var players []struct {
		ID        string   `json:"id"`
		Hand      []string `json:"hand"`
		Connected bool     `json:"connected"`
	}
	if err := json.Unmarshal(playersJSON, &players); err != nil {
		return nil, fmt.Errorf("load game: unmarshal players (gameID=%s): %w", gameID, err)
	}
	for _, p := range players {
		gm.Players = append(gm.Players, &PlayerModel{ID: p.ID, Hand: p.Hand, Connected: p.Connected})
	}

	if err := validateGameModelForPersistence(gm); err != nil {
		return nil, fmt.Errorf("saved game data is inconsistent (game %s): %w", gameID, err)
	}

	return gm, nil
}

// LobbyEntry represents a player's status in the lobby.
type LobbyEntry struct {
	PlayerID        string    // Player's unique identifier (same as user id)
	Ready           bool      // Whether player has marked themselves as ready
	SearchStartedAt time.Time // When the current search session started (widens match range over time)
	Rating          int       // Cached rating from users.rating for matchmaking
}

// LobbyUpsert adds or updates a player's lobby entry.
// It first ensures the player exists in the players table, then updates their lobby status.
// This function sets the player's connected status to true.
// The playerID should be a valid user_id that exists in the users table.
func (d *DB) LobbyUpsert(ctx context.Context, playerID string, ready bool) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("lobby upsert: %w", err)
	}

	// First verify that the user exists in the users table
	// This prevents foreign key constraint violations
	var userExists bool
	err := d.queryRow(ctx, sqlUserExists, playerID).Scan(&userExists)
	if err != nil {
		return fmt.Errorf("lobby upsert: check user exists (playerID=%s): %w", playerID, err)
	}
	if !userExists {
		return fmt.Errorf("lobby upsert: user does not exist (playerID=%s): user must be registered before joining lobby", playerID)
	}

	// Now ensure the player exists in the players table
	// Set user_id to the same as id (since player ID = user ID for authenticated users)
	// Only update user_id if it's currently NULL (preserve existing user_id if set)
	_, err = d.exec(ctx, sqlLobbyEnsurePlayer, playerID, playerID)
	if err != nil {
		return fmt.Errorf("lobby upsert: ensure player exists (playerID=%s): %w", playerID, err)
	}

	_, err = d.exec(ctx, sqlLobbyUpsertRow, playerID, ready)
	if err != nil {
		return fmt.Errorf("lobby upsert: upsert lobby entry (playerID=%s, ready=%v): %w", playerID, ready, err)
	}

	d.lobby.invalidate()
	return nil
}

// LobbyList retrieves all players currently in the lobby with their ready status.
// Returns a slice of LobbyEntry sorted by database order.
func (d *DB) LobbyList(ctx context.Context) ([]LobbyEntry, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if cached, ok := d.lobby.get(); ok {
		return cached, nil
	}

	version := d.lobby.currentVersion()
	rows, err := d.query(ctx, sqlLobbyList)
	if err != nil {
		return nil, fmt.Errorf("lobby list: query lobby: %w", err)
	}
	defer rows.Close()

	var res []LobbyEntry
	for rows.Next() {
		var e LobbyEntry
		if err := rows.Scan(&e.PlayerID, &e.Ready, &e.SearchStartedAt, &e.Rating); err != nil {
			return nil, fmt.Errorf("lobby list: scan lobby entry: %w", err)
		}
		res = append(res, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lobby list: rows error: %w", err)
	}

	d.lobby.store(res, version)
	return res, nil
}

// LobbyRemove removes a player from the lobby.
// This is called when a player leaves the lobby or joins a game.
func (d *DB) LobbyRemove(ctx context.Context, playerID string) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("lobby remove: %w", err)
	}

	_, err := d.exec(ctx, sqlLobbyRemove, playerID)
	if err != nil {
		return fmt.Errorf("lobby remove: remove player from lobby (playerID=%s): %w", playerID, err)
	}
	d.lobby.invalidate()
	return nil
}

// CountActiveGames returns the number of unfinished games.
func (d *DB) CountActiveGames(ctx context.Context) (int, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	var n int
	if err := d.conn.QueryRowContext(ctx, `SELECT count(*) FROM games WHERE finished = false`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count active games: %w", err)
	}
	return n, nil
}

// ResetAllConnections sets all players' connected flag to false and clears the lobby
// This should be called on server startup to ensure a clean state
func (d *DB) ResetAllConnections(ctx context.Context) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	// Set all players' connected flag to false
	_, err := d.conn.ExecContext(ctx, `UPDATE players SET connected = false, updated_at = now()`)
	if err != nil {
		return fmt.Errorf("reset all connections: reset connected flags: %w", err)
	}

	// Clear the lobby
	_, err = d.conn.ExecContext(ctx, `DELETE FROM lobby`)
	if err != nil {
		return fmt.Errorf("reset all connections: clear lobby: %w", err)
	}

	d.lobby.invalidate()
	util.LogInfo("Reset all player connections and cleared lobby")
	return nil
}

// UpdatePlayerConnected updates the connected status of a player in the database.
func (d *DB) UpdatePlayerConnected(ctx context.Context, playerID string, connected bool) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	if err := util.ValidatePlayerID(playerID); err != nil {
		return fmt.Errorf("update player connected: %w", err)
	}
	_, err := d.exec(ctx, sqlUpdatePlayerConn, connected, playerID)
	if err != nil {
		return fmt.Errorf("update player connected (playerID=%s, connected=%v): %w", playerID, connected, err)
	}
	return nil
}

// GetActiveGameForPlayer finds an active (non-finished) game for a given player.
// Returns the game ID if found, empty string if no active game exists.
func (d *DB) GetActiveGameForPlayer(ctx context.Context, playerID string) (string, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	if err := util.ValidatePlayerID(playerID); err != nil {
		return "", fmt.Errorf("get active game for player: %w", err)
	}
	rows, err := d.query(ctx, sqlGetActiveGameForPlayer, playerID)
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

// GetExpiredGames returns ids of unfinished games whose current turn started at or before startedBefore.
func (d *DB) GetExpiredGames(ctx context.Context, startedBefore time.Time) ([]string, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	rows, err := d.query(ctx, sqlGetExpiredGames, startedBefore.UTC())
	if err != nil {
		return nil, fmt.Errorf("get expired games: query: %w", err)
	}
	defer rows.Close()

	var gameIDs []string
	for rows.Next() {
		var gameID string
		if err := rows.Scan(&gameID); err != nil {
			return nil, fmt.Errorf("get expired games: scan: %w", err)
		}
		gameIDs = append(gameIDs, gameID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get expired games: rows: %w", err)
	}
	return gameIDs, nil
}

// FilterFinishedGames returns those of the given games that are finished.
func (d *DB) FilterFinishedGames(ctx context.Context, gameIDs []string) ([]string, error) {
	if len(gameIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	rows, err := d.conn.QueryContext(ctx, `SELECT id FROM games WHERE finished AND id = ANY($1)`, pq.Array(gameIDs))
	if err != nil {
		return nil, fmt.Errorf("filter finished games: query: %w", err)
	}
	defer rows.Close()

	var finished []string
	for rows.Next() {
		var gameID string
		if err := rows.Scan(&gameID); err != nil {
			return nil, fmt.Errorf("filter finished games: scan: %w", err)
		}
		finished = append(finished, gameID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("filter finished games: rows: %w", err)
	}
	return finished, nil
}
