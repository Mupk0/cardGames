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
	"time"

	"github.com/Mupk0/cardGames/internal/rating"
	"github.com/Mupk0/cardGames/internal/util"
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

// GameModel is a stored game of any kind. The rules of its kind understand the position, see package games.
type GameModel struct {
	ID              string
	Kind            string          // which game is played, for example "durak"; it does not change
	PlayerIDs       []string        // sorted when loaded; the order of the turns is a part of the position
	Position        json.RawMessage // everything the rules depend on
	CurrentPlayerID string          // whose turn it is; empty in a finished game
	WinnerID        string          // the id of the LOSER; empty for a draw and in an unfinished game
	Finished        bool
	Unrated         bool      // a game with a friend or with the bot: it does not change the statistics of the players
	FinishReason    string    // why the game has ended; empty if it is not finished or the reason is unknown
	StartTime       time.Time // UTC
	TurnStartTime   time.Time // when the current player's turn started, UTC
}

// GameEvent is an action in a game. It is saved together with the position after it, see the table game_events.
type GameEvent struct {
	Action   string          // the command of the player or one of the constants below
	PlayerID string          // whose action it is; empty for the start
	Details  json.RawMessage // a JSON object, or nil
}

// Actions that are not commands of players. A game that ends without a move has its finish reason as the action.
const (
	EventStart   = "start"
	EventTimeout = "timeout" // the server has moved for the player
)

// validateIDs checks the ids of a game and its players before saving and after loading.
func validateIDs(g *GameModel) error {
	if err := util.ValidateGameID(g.ID); err != nil {
		return fmt.Errorf("game id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.CurrentPlayerID); err != nil {
		return fmt.Errorf("current player id: %w", err)
	}
	if err := util.ValidateOptionalPlayerID(g.WinnerID); err != nil {
		return fmt.Errorf("winner id: %w", err)
	}
	for i, id := range g.PlayerIDs {
		if err := util.ValidatePlayerID(id); err != nil {
			return fmt.Errorf("player #%d id: %w", i+1, err)
		}
	}
	return nil
}

// ErrGameFinished is returned when saving a game that is already finished in the database.
var ErrGameFinished = errors.New("game is already finished")

// CreateGame saves a new game together with rows for its players, who must be registered users or BotID, and the first event.
func (d *DB) CreateGame(ctx context.Context, game *GameModel) error {
	return d.saveGame(ctx, game, GameEvent{Action: EventStart}, true, nil)
}

// SaveGame updates the state of a game: everything but its kind, players and start. The event is what has
// changed the game; it is added in the same transaction.
// A finished game is immutable: saving over it returns ErrGameFinished and changes nothing. The same
// error is returned for a game that does not exist.
func (d *DB) SaveGame(ctx context.Context, game *GameModel, event GameEvent) error {
	return d.saveGame(ctx, game, event, false, nil)
}

// SaveGameWith is SaveGame with an extra step that runs in the same transaction after the game is
// written. If inTx fails, the game is not saved either.
func (d *DB) SaveGameWith(ctx context.Context, game *GameModel, event GameEvent, inTx func(tx *sql.Tx) error) error {
	return d.saveGame(ctx, game, event, false, inTx)
}

func (d *DB) saveGame(ctx context.Context, game *GameModel, event GameEvent, create bool, inTx func(tx *sql.Tx) error) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if err := validateIDs(game); err != nil {
		return fmt.Errorf("cannot save game: %w", err)
	}
	if game.Kind == "" || len(game.Position) == 0 {
		return fmt.Errorf("cannot save game (gameID=%s): no kind or position", game.ID)
	}
	if event.Action == "" {
		return fmt.Errorf("cannot save game (gameID=%s): no action in the event", game.ID)
	}

	tx, err := d.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save game: begin transaction (gameID=%s): %w", game.ID, err)
	}
	defer tx.Rollback()

	turnStartTime := sql.NullTime{Time: game.TurnStartTime.UTC(), Valid: !game.TurnStartTime.IsZero()}
	query := sqlUpdateGame
	args := []any{game.ID, []byte(game.Position), game.CurrentPlayerID, game.WinnerID, game.Finished, turnStartTime}
	if create {
		startTime := game.StartTime
		if startTime.IsZero() {
			startTime = time.Now()
		}
		query = sqlInsertGame
		args = append(args, game.Kind, startTime.UTC(), !game.Unrated)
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

	if create {
		ids := pq.Array(game.PlayerIDs)
		if _, err := tx.ExecContext(ctx, sqlInsertPlayers, ids); err != nil {
			return fmt.Errorf("save game: insert players (gameID=%s): %w", game.ID, err)
		}
		if _, err := tx.ExecContext(ctx, sqlInsertGamePlayers, game.ID, ids); err != nil {
			return fmt.Errorf("save game: insert players of the game (gameID=%s): %w", game.ID, err)
		}
	}

	details := sql.NullString{String: string(event.Details), Valid: len(event.Details) > 0}
	if _, err := tx.ExecContext(ctx, sqlInsertEvent, game.ID, event.Action, event.PlayerID, details); err != nil {
		return fmt.Errorf("save game: write event (gameID=%s): %w", game.ID, err)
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

// LoadGame returns a game by its id, or an error if there is no such game.
func (d *DB) LoadGame(ctx context.Context, gameID string) (*GameModel, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if err := util.ValidateGameID(gameID); err != nil {
		return nil, fmt.Errorf("load game: %w", err)
	}

	gm := &GameModel{ID: gameID}
	var position []byte
	var turnStartTime sql.NullTime
	var rated bool
	if err := d.queryRow(ctx, sqlLoadGame, gameID).Scan(&gm.Kind, &position, &gm.CurrentPlayerID, &gm.WinnerID, &gm.Finished,
		&gm.FinishReason, &gm.StartTime, &turnStartTime, &rated, pq.Array(&gm.PlayerIDs)); err != nil {
		return nil, fmt.Errorf("load game: scan game row (gameID=%s): %w", gameID, err)
	}
	gm.Position = position
	gm.Unrated = !rated
	gm.StartTime = gm.StartTime.UTC()
	if turnStartTime.Valid {
		gm.TurnStartTime = turnStartTime.Time.UTC()
	}
	if err := validateIDs(gm); err != nil {
		return nil, fmt.Errorf("saved game data is inconsistent (game %s): %w", gameID, err)
	}
	return gm, nil
}

// LobbyEntry represents a player's status in the lobby.
type LobbyEntry struct {
	PlayerID        string    // Player's unique identifier (same as user id)
	Ready           bool      // Whether player has marked themselves as ready
	Kind            string    // The game a ready player looks for; means nothing for the others
	SearchStartedAt time.Time // When the current search session started (widens match range over time)
	Rating          int       // In the game of Kind, for matchmaking
	Guest           bool      // Plays without an account, only with other guests
}

// LobbyUpsert adds or updates a player's lobby entry.
// It first ensures the player exists in the players table, then updates their lobby status.
// The playerID should be a valid user_id that exists in the users table.
// The kind is the game that a ready player looks for; looking for another one starts the search again.
func (d *DB) LobbyUpsert(ctx context.Context, playerID string, ready bool, kind string) error {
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

	_, err = d.exec(ctx, sqlLobbyUpsertRow, playerID, ready, kind)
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
	rows, err := d.query(ctx, sqlLobbyList, rating.DefaultRating)
	if err != nil {
		return nil, fmt.Errorf("lobby list: query lobby: %w", err)
	}
	defer rows.Close()

	var res []LobbyEntry
	for rows.Next() {
		var e LobbyEntry
		if err := rows.Scan(&e.PlayerID, &e.Ready, &e.Kind, &e.SearchStartedAt, &e.Rating, &e.Guest); err != nil {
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

// ForgetLobby must be called after a change of the users that LobbyList shows: it keeps the last result.
func (d *DB) ForgetLobby() { d.lobby.invalidate() }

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

// CountOverdueGames returns the number of unfinished games whose current turn started at or before startedBefore.
func (d *DB) CountOverdueGames(ctx context.Context, startedBefore time.Time) (int, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	var n int
	if err := d.conn.QueryRowContext(ctx, `SELECT count(*) FROM games WHERE finished = false AND turn_start_time <= $1`, startedBefore.UTC()).Scan(&n); err != nil {
		return 0, fmt.Errorf("count overdue games: %w", err)
	}
	return n, nil
}

// ClearLobby removes all players from the lobby. Call it on server startup: nobody is connected yet.
func (d *DB) ClearLobby(ctx context.Context) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	if _, err := d.conn.ExecContext(ctx, `DELETE FROM lobby`); err != nil {
		return fmt.Errorf("clear lobby: %w", err)
	}
	d.lobby.invalidate()
	util.LogInfo("Cleared the lobby")
	return nil
}

// RestartTurns gives the current player of every unfinished game a full turn from now. Call it on server
// startup: nobody could move while the server was down. It returns the number of games.
func (d *DB) RestartTurns(ctx context.Context) (int64, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	res, err := d.conn.ExecContext(ctx, sqlRestartTurns, time.Now().UTC())
	if err != nil {
		return 0, fmt.Errorf("restart turns: %w", err)
	}
	return res.RowsAffected()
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

// Turn is the current turn of an unfinished game.
type Turn struct {
	GameID, Kind, PlayerID string
	Start                  time.Time
}

// ListTurns returns the current turns of unfinished games that started at or before startedBefore.
func (d *DB) ListTurns(ctx context.Context, startedBefore time.Time) ([]Turn, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	rows, err := d.query(ctx, sqlListTurns, startedBefore.UTC())
	if err != nil {
		return nil, fmt.Errorf("list turns: query: %w", err)
	}
	defer rows.Close()

	var turns []Turn
	for rows.Next() {
		var t Turn
		if err := rows.Scan(&t.GameID, &t.Kind, &t.PlayerID, &t.Start); err != nil {
			return nil, fmt.Errorf("list turns: scan: %w", err)
		}
		turns = append(turns, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list turns: rows: %w", err)
	}
	return turns, nil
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
