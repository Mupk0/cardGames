package db

import (
	"context"
	"database/sql"
	"fmt"
)

const (
	sqlLoadGame = `
		SELECT kind, position, current_player, winner, finished, COALESCE(finish_reason, ''), created_at, turn_start_time, rated,
			ARRAY(SELECT gp.player_id FROM game_players gp WHERE gp.game_id = games.id ORDER BY gp.player_id COLLATE "C")
		FROM games WHERE id = $1`

	sqlInsertGame = `
		INSERT INTO games (id, position, current_player, winner, finished, turn_start_time, kind, created_at, rated)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

	// The bot has no account
	sqlInsertPlayers = `INSERT INTO players (id, user_id) SELECT id, NULLIF(id, '` + BotID + `') FROM unnest($1::text[]) AS id ON CONFLICT (id) DO NOTHING`

	sqlInsertGamePlayers = `INSERT INTO game_players (game_id, player_id) SELECT $1, unnest($2::text[])`

	// The transaction has already written the row of the game, and so locked it: the numbers cannot repeat
	sqlInsertEvent = `
		INSERT INTO game_events (game_id, seq, action, player_id, details, position)
		SELECT id, (SELECT COALESCE(max(seq), 0) + 1 FROM game_events WHERE game_id = $1), $2, $3, $4::jsonb, position
		FROM games WHERE id = $1`

	sqlUpdateGame = `
		UPDATE games SET
			position = $2, current_player = $3, winner = $4, finished = $5, turn_start_time = $6,
			finish_reason = NULLIF($7, ''), finished_at = CASE WHEN $5 THEN now() END,
			updated_at = now()
		WHERE id = $1 AND NOT finished`

	sqlGetActiveGameForPlayer = `
		SELECT gp.game_id
		FROM game_players gp
		INNER JOIN games g ON g.id = gp.game_id AND NOT g.finished
		WHERE gp.player_id = $1
		LIMIT 1`
	sqlListTurns    = `SELECT id, kind, current_player, turn_start_time FROM games WHERE finished = false AND turn_start_time <= $1`
	sqlRestartTurns = `UPDATE games SET turn_start_time = $1 WHERE finished = false AND turn_start_time < $1`
	sqlLobbyList    = `
		SELECT l.player_id, l.ready, l.kind, l.search_started_at, COALESCE(r.rating, $1), u.is_guest
		FROM lobby l
		INNER JOIN users u ON u.id = l.player_id
		LEFT JOIN ratings r ON r.user_id = u.id AND r.kind = l.kind
		ORDER BY l.search_started_at ASC`
	sqlUserExists        = `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`
	sqlLobbyRemove       = `DELETE FROM lobby WHERE player_id=$1`
	sqlLobbyEnsurePlayer = `
		INSERT INTO players (id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (id) DO UPDATE SET user_id = EXCLUDED.user_id, updated_at = now()
		WHERE players.user_id IS NULL`
	sqlLobbyUpsertRow = `
		INSERT INTO lobby (player_id, ready, kind, updated_at, search_started_at)
		VALUES ($1, $2, $3, now(), now())
		ON CONFLICT (player_id) DO UPDATE SET
			ready = EXCLUDED.ready,
			kind = EXCLUDED.kind,
			updated_at = now(),
			search_started_at = CASE
				WHEN EXCLUDED.ready AND (NOT lobby.ready OR lobby.kind <> EXCLUDED.kind) THEN now()
				ELSE lobby.search_started_at
			END`
)

// prepareStatements prepares frequent queries, so that PostgreSQL does not parse them every time.
func (d *DB) prepareStatements(ctx context.Context) error {
	d.stmts = make(map[string]*sql.Stmt)
	for _, query := range []string{
		sqlLoadGame, sqlGetActiveGameForPlayer, sqlListTurns, sqlLobbyList, sqlUserExists,
		sqlLobbyRemove, sqlLobbyEnsurePlayer, sqlLobbyUpsertRow, sqlTakeUnseenResult,
		sqlUpdateGame, sqlInsertEvent, // every move
	} {
		st, err := d.conn.PrepareContext(ctx, query)
		if err != nil {
			d.closeStatements()
			return fmt.Errorf("prepare statements: %w", err)
		}
		d.stmts[query] = st
	}
	return nil
}

func (d *DB) closeStatements() {
	for _, st := range d.stmts {
		_ = st.Close()
	}
	d.stmts = nil
}

// The following functions use a prepared statement if there is one for the query.

func (d *DB) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if st := d.stmts[query]; st != nil {
		return st.QueryContext(ctx, args...)
	}
	return d.conn.QueryContext(ctx, query, args...)
}

func (d *DB) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	if st := d.stmts[query]; st != nil {
		return st.QueryRowContext(ctx, args...)
	}
	return d.conn.QueryRowContext(ctx, query, args...)
}

func (d *DB) execTx(ctx context.Context, tx *sql.Tx, query string, args ...any) (sql.Result, error) {
	if st := d.stmts[query]; st != nil {
		return tx.StmtContext(ctx, st).ExecContext(ctx, args...)
	}
	return tx.ExecContext(ctx, query, args...)
}

func (d *DB) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if st := d.stmts[query]; st != nil {
		return st.ExecContext(ctx, args...)
	}
	return d.conn.ExecContext(ctx, query, args...)
}
