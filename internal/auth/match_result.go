package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mupk0/cardsGo/internal/rating"
	"github.com/lib/pq"
)

// ApplyMatchResultTx records one loss for loserID and one win for every other player, inside the
// caller's transaction. For exactly two players it also applies Elo deltas,
// which are smaller for repeated wins over the same opponent. An empty loserID means a draw,
// which changes nothing. The rating of every player before and after the game is saved for the history.
// It returns the IDs of the updated users: the caller must pass them to Accounts.InvalidateUserCache once the
// transaction has committed.
func ApplyMatchResultTx(ctx context.Context, tx *sql.Tx, gameID string, playerIDs []string, loserID string) ([]string, error) {
	type participant struct {
		playerID, userID string
		rating, games    int
	}

	// Lock users in a stable order so that concurrent matches cannot deadlock.
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id, u.id, u.rating, u.wins + u.losses
		FROM players p
		INNER JOIN users u ON u.id = p.user_id
		WHERE p.id = ANY($1)
		ORDER BY u.id
		FOR UPDATE OF u`, pq.Array(playerIDs))
	if err != nil {
		return nil, fmt.Errorf("apply match result: load users: %w", err)
	}
	defer rows.Close()

	var found []participant
	for rows.Next() {
		var p participant
		if err := rows.Scan(&p.playerID, &p.userID, &p.rating, &p.games); err != nil {
			return nil, fmt.Errorf("apply match result: scan user: %w", err)
		}
		found = append(found, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("apply match result: rows: %w", err)
	}

	deltas := make(map[string]int, len(found))
	if loserID != "" && len(playerIDs) == 2 && len(found) == 2 {
		winner, loser := found[0], found[1]
		if winner.playerID == loserID {
			winner, loser = loser, winner
		}
		// Finishing games of the same players wait for each other because of the locks above, so none is missed
		var winsBefore int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*)
			FROM games g
			INNER JOIN game_players w ON w.game_id = g.id AND w.player_id = $1
			INNER JOIN game_players l ON l.game_id = g.id AND l.player_id = $2
			WHERE g.finished AND g.rated AND g.winner = $2 AND g.id <> $3 AND g.finished_at > $4`,
			winner.playerID, loser.playerID, gameID, time.Now().Add(-rating.RepeatWindow).UTC()).Scan(&winsBefore); err != nil {
			return nil, fmt.Errorf("apply match result: count earlier wins (gameID=%s): %w", gameID, err)
		}
		deltas[winner.playerID], deltas[loser.playerID] = rating.DeltasAfterMatch(
			winner.rating, loser.rating, winner.games, loser.games, winsBefore)
	}

	userIDs := make([]string, 0, len(found))
	for _, p := range found {
		newRating := p.rating
		if loserID != "" {
			newRating = max(rating.Floor, p.rating+deltas[p.playerID])
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE game_players SET rating_before = $3, rating_after = $4
			WHERE game_id = $1 AND player_id = $2`, gameID, p.playerID, p.rating, newRating); err != nil {
			return nil, fmt.Errorf("apply match result: save rating (gameID=%s): %w", gameID, err)
		}
		if loserID == "" {
			continue
		}
		win, loss := 1, 0
		if p.playerID == loserID {
			win, loss = 0, 1
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE users
			SET wins = wins + $2,
			    losses = losses + $3,
			    rating = $4,
			    updated_at = now()
			WHERE id = $1`, p.userID, win, loss, newRating); err != nil {
			return nil, fmt.Errorf("apply match result: update user (userID=%s): %w", p.userID, err)
		}
		userIDs = append(userIDs, p.userID)
	}
	return userIDs, nil
}
