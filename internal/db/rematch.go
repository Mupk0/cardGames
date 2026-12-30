package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// LastGame is the last finished game of a player.
type LastGame struct {
	GameID     string
	OpponentID string // empty if there is no such game
	Kind       string
	Rated      bool
}

// LastGame returns the player's last game, if it has finished since the given time.
func (d *DB) LastGame(ctx context.Context, playerID string, since time.Time) (LastGame, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	var last LastGame
	err := d.conn.QueryRowContext(ctx, `
		SELECT g.id, other.player_id, g.kind, g.rated
		FROM game_players me
		INNER JOIN games g ON g.id = me.game_id AND g.finished
		INNER JOIN game_players other ON other.game_id = g.id AND other.player_id <> me.player_id
		WHERE me.player_id = $1 AND g.finished_at > $2
		ORDER BY g.finished_at DESC
		LIMIT 1`, playerID, since.UTC()).Scan(&last.GameID, &last.OpponentID, &last.Kind, &last.Rated)
	if errors.Is(err, sql.ErrNoRows) {
		return LastGame{}, nil
	}
	if err != nil {
		return LastGame{}, fmt.Errorf("last game: %w", err)
	}
	return last, nil
}
