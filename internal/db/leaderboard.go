package db

import (
	"context"
	"fmt"

	"github.com/Mupk0/cardsGo/internal/util"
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
		SELECT id, username, rating, COALESCE(wins, 0) AS wins, COALESCE(losses, 0) AS losses,
			RANK() OVER (ORDER BY rating DESC) AS place,
			ROW_NUMBER() OVER (ORDER BY rating DESC, COALESCE(wins, 0) DESC, username) AS position
		FROM users
		WHERE COALESCE(wins, 0) + COALESCE(losses, 0) > 0
	) ranked
	WHERE position <= $2 OR id = $1
	ORDER BY position`

// Leaderboard returns the best limit players by rating. If the given player is ranked lower, their row
// follows as the last one.
func (d *DB) Leaderboard(ctx context.Context, playerID string, limit int) ([]Leader, error) {
	if err := util.ValidatePlayerID(playerID); err != nil {
		return nil, fmt.Errorf("leaderboard: %w", err)
	}
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()

	rows, err := d.query(ctx, sqlLeaderboard, playerID, limit)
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
