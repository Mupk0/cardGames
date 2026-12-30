package db

import (
	"context"
	"fmt"

	"github.com/Mupk0/cardGames/internal/util"
)

// Leader is a row of the leaderboard.
type Leader struct {
	PlayerID             string
	Place                int // players with the same rating share a place
	Username             string
	Rating, Wins, Losses int
}

// Players without a won or lost game still have the initial rating, so they are not ranked.
const sqlLeaderboard = `
	SELECT id, place, username, rating, wins, losses
	FROM (
		SELECT u.id, u.username, r.rating, r.wins, r.losses,
			RANK() OVER (ORDER BY r.rating DESC) AS place,
			ROW_NUMBER() OVER (ORDER BY r.rating DESC, r.wins DESC, u.username) AS position
		FROM ratings r
		INNER JOIN users u ON u.id = r.user_id
		WHERE r.kind = $3 AND r.wins + r.losses > 0
	) ranked
	WHERE position <= $2 OR id = $1
	ORDER BY position`

// Leaderboard returns the best limit players of one kind of game by rating. If the given player is ranked lower, their row
// follows as the last one.
func (d *DB) Leaderboard(ctx context.Context, kind, playerID string, limit int) ([]Leader, error) {
	if err := util.ValidatePlayerID(playerID); err != nil {
		return nil, fmt.Errorf("leaderboard: %w", err)
	}
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	rows, err := d.query(ctx, sqlLeaderboard, playerID, limit, kind)
	if err != nil {
		return nil, fmt.Errorf("leaderboard: %w", err)
	}
	defer rows.Close()
	var leaders []Leader
	for rows.Next() {
		var l Leader
		if err := rows.Scan(&l.PlayerID, &l.Place, &l.Username, &l.Rating, &l.Wins, &l.Losses); err != nil {
			return nil, fmt.Errorf("leaderboard: scan: %w", err)
		}
		leaders = append(leaders, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("leaderboard: rows: %w", err)
	}
	return leaders, nil
}
