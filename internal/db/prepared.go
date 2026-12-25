package db

import (
	"context"
	"database/sql"
	"fmt"
)

const (
	sqlLoadGame = `
		SELECT current_round, current_player, attacker_id, defender_id, phase, trump_card, deck, pending_attacks, discarded_cards, table_cards, last_defend_attack, last_defend_card, winner, finished, COALESCE(finish_reason, ''), created_at, turn_start_time,
			(SELECT COALESCE(json_agg(json_build_object('id', gp.player_id, 'hand', gp.hand, 'connected', COALESCE(p.connected, false))), '[]')
			FROM game_players gp
			LEFT JOIN players p ON p.id = gp.player_id
			WHERE gp.game_id = games.id)
		FROM games WHERE id = $1`
	sqlInsertGame = `
		INSERT INTO games (id, current_round, current_player, attacker_id, defender_id, phase, trump_card, deck, pending_attacks, discarded_cards, table_cards, last_defend_attack, last_defend_card, winner, finished, turn_start_time, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`
	sqlUpdateGame = `
		UPDATE games SET
			current_round = $2, current_player = $3, attacker_id = $4, defender_id = $5, phase = $6, trump_card = $7,
			deck = $8, pending_attacks = $9, discarded_cards = $10, table_cards = $11,
			last_defend_attack = $12, last_defend_card = $13, winner = $14, finished = $15, turn_start_time = $16,
			finish_reason = NULLIF($17, ''), finished_at = CASE WHEN $15 THEN now() END,
			updated_at = now()
		WHERE id = $1 AND NOT finished`
	sqlGetActiveGameForPlayer = `
		SELECT gp.game_id
		FROM game_players gp
		INNER JOIN games g ON g.id = gp.game_id AND NOT g.finished
		WHERE gp.player_id = $1
		LIMIT 1`
	sqlGetExpiredGames = `SELECT id FROM games WHERE finished = false AND turn_start_time <= $1`
	sqlLobbyList       = `
		SELECT l.player_id, l.ready, l.search_started_at, u.rating
		FROM lobby l
		INNER JOIN users u ON u.id = l.player_id
		ORDER BY l.search_started_at ASC`
	sqlUserExists        = `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`
	sqlUpdatePlayerConn  = `UPDATE players SET connected = $1, updated_at = now() WHERE id = $2`
	sqlLobbyRemove       = `DELETE FROM lobby WHERE player_id=$1`
	sqlLobbyEnsurePlayer = `
		INSERT INTO players (id, connected, user_id, updated_at)
		VALUES ($1, true, $2, now())
		ON CONFLICT (id) DO UPDATE SET 
			connected = true, 
			user_id = COALESCE(players.user_id, EXCLUDED.user_id),
			updated_at = now()`
	sqlLobbyUpsertRow = `
		INSERT INTO lobby (player_id, ready, updated_at, search_started_at)
		VALUES ($1, $2, now(), CASE WHEN $2 THEN now() ELSE now() END)
		ON CONFLICT (player_id) DO UPDATE SET
			ready = EXCLUDED.ready,
			updated_at = now(),
			search_started_at = CASE
				WHEN EXCLUDED.ready AND NOT lobby.ready THEN now()
				WHEN EXCLUDED.ready THEN lobby.search_started_at
				ELSE lobby.search_started_at
			END`
)

// prepareStatements prepares frequent queries, so that PostgreSQL does not parse them every time.
func (d *DB) prepareStatements(ctx context.Context) error {
	d.stmts = make(map[string]*sql.Stmt)
	for _, query := range []string{
		sqlLoadGame, sqlGetActiveGameForPlayer, sqlGetExpiredGames, sqlLobbyList, sqlUserExists,
		sqlUpdatePlayerConn, sqlLobbyRemove, sqlLobbyEnsurePlayer, sqlLobbyUpsertRow,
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

func (d *DB) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if st := d.stmts[query]; st != nil {
		return st.ExecContext(ctx, args...)
	}
	return d.conn.ExecContext(ctx, query, args...)
}
