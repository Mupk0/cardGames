package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// LastOpponent returns the opponent in the player's last game, or "" if none has finished since the given
// time, and whether that game was rated.
func (d *DB) LastOpponent(ctx context.Context, playerID string, since time.Time) (opponentID string, rated bool, err error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	err = d.conn.QueryRowContext(ctx, `
		SELECT other.player_id, g.rated
		FROM game_players me
		INNER JOIN games g ON g.id = me.game_id AND g.finished
		INNER JOIN game_players other ON other.game_id = g.id AND other.player_id <> me.player_id
		WHERE me.player_id = $1 AND g.finished_at > $2
		ORDER BY g.finished_at DESC
		LIMIT 1`, playerID, since.UTC()).Scan(&opponentID, &rated)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("last opponent: %w", err)
	}
	return opponentID, rated, nil
}
