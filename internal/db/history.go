package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mupk0/cardGames/internal/util"
)

// HistoryEntry is a finished game as seen by one of its players.
type HistoryEntry struct {
	GameID, Kind              string
	FinishedAt                time.Time
	LoserID                   string // empty for a draw
	FinishReason              string
	Opponent                  string // username, empty if the account no longer exists
	RatingBefore, RatingAfter sql.NullInt64
}

const sqlGameHistory = `
	SELECT g.id, g.kind, g.finished_at, g.winner, COALESCE(g.finish_reason, ''),
		COALESCE((SELECT u.username
			FROM game_players o
			INNER JOIN users u ON u.id = o.player_id
			WHERE o.game_id = g.id AND o.player_id <> gp.player_id
			LIMIT 1), ''),
		gp.rating_before, gp.rating_after
	FROM game_players gp
	INNER JOIN games g ON g.id = gp.game_id AND g.finished_at IS NOT NULL
	WHERE gp.player_id = $1
		AND NOT EXISTS (SELECT 1 FROM game_players bot WHERE bot.game_id = g.id AND bot.player_id = '` + BotID + `')
		AND ($2 = '' OR (g.finished_at, g.id) < (SELECT last.finished_at, last.id FROM games last WHERE last.id = $2))
		AND ($4 = '' OR g.kind = $4)
	ORDER BY g.finished_at DESC, g.id DESC
	LIMIT $3`

// GameHistory returns up to limit finished games of the player, the latest first. If before is not empty,
// only games that ended earlier than that game are returned; if kind is not empty, only games of that kind. Games with the bot are left out.
func (d *DB) GameHistory(ctx context.Context, playerID, kind, before string, limit int) ([]HistoryEntry, error) {
	if err := util.ValidatePlayerID(playerID); err != nil {
		return nil, fmt.Errorf("game history: %w", err)
	}
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	rows, err := d.query(ctx, sqlGameHistory, playerID, before, limit, kind)
	if err != nil {
		return nil, fmt.Errorf("game history (playerID=%s): %w", playerID, err)
	}
	defer rows.Close()
	var entries []HistoryEntry
	for rows.Next() {
		var e HistoryEntry
		if err := rows.Scan(&e.GameID, &e.Kind, &e.FinishedAt, &e.LoserID, &e.FinishReason, &e.Opponent, &e.RatingBefore, &e.RatingAfter); err != nil {
			return nil, fmt.Errorf("game history: scan (playerID=%s): %w", playerID, err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("game history: rows (playerID=%s): %w", playerID, err)
	}
	return entries, nil
}
