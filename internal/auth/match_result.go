package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mupk0/cardGames/internal/rating"
	"github.com/lib/pq"
)

// ApplyMatchResultTx records one loss for loserID and one win for every other player in the given kind of game, inside
// the caller's transaction. For exactly two players it also applies Elo deltas,
// which are smaller for repeated wins over the same opponent. An empty loserID means a draw,
// which changes nothing. The rating of every player before and after the game is saved for the history.
// It returns the IDs of the updated users: the caller must pass them to Accounts.InvalidateUserCache once the
// transaction has committed.
func ApplyMatchResultTx(ctx context.Context, tx *sql.Tx, gameID, kind string, playerIDs []string, loserID string) ([]string, error) {
	found, err := lockParticipants(ctx, tx, kind, playerIDs)
	if err != nil {
		return nil, fmt.Errorf("apply match result: %w", err)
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
			WHERE g.finished AND g.rated AND g.kind = $5 AND g.winner = $2 AND g.id <> $3 AND g.finished_at > $4`,
			winner.playerID, loser.playerID, gameID, time.Now().Add(-rating.RepeatWindow).UTC(), kind).Scan(&winsBefore); err != nil {
			return nil, fmt.Errorf("apply match result: count earlier wins (gameID=%s): %w", gameID, err)
		}
		deltas[winner.playerID], deltas[loser.playerID] = rating.DeltasAfterMatch(kind, winner.stats, loser.stats, winsBefore)
	}

	userIDs := make([]string, 0, len(found))
	for _, p := range found {
		newRating := p.stats.Rating
		if loserID != "" {
			newRating = max(rating.Floor, newRating+deltas[p.playerID])
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE game_players SET rating_before = $3, rating_after = $4
			WHERE game_id = $1 AND player_id = $2`, gameID, p.playerID, p.stats.Rating, newRating); err != nil {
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
			INSERT INTO ratings (user_id, kind, rating, wins, losses)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, kind) DO UPDATE SET
				rating = EXCLUDED.rating,
				wins = ratings.wins + EXCLUDED.wins,
				losses = ratings.losses + EXCLUDED.losses`, p.userID, kind, newRating, win, loss); err != nil {
			return nil, fmt.Errorf("apply match result: update rating (userID=%s): %w", p.userID, err)
		}
		userIDs = append(userIDs, p.userID)
	}
	return userIDs, nil
}

type participant struct {
	playerID, userID string
	stats            rating.Stats
}

// lockParticipants returns the players who have accounts. No other result of theirs can be written until the end of
// the transaction.
func lockParticipants(ctx context.Context, tx *sql.Tx, kind string, playerIDs []string) ([]participant, error) {
	// The users are locked and not their ratings, which may not exist yet. In a stable order, so that concurrent
	// matches cannot deadlock.
	if _, err := tx.ExecContext(ctx, `
		SELECT 1
		FROM users u
		INNER JOIN players p ON p.user_id = u.id
		WHERE p.id = ANY($1)
		ORDER BY u.id
		FOR UPDATE OF u`, pq.Array(playerIDs)); err != nil {
		return nil, fmt.Errorf("lock users: %w", err)
	}
	// A query of its own: the one above could see the ratings as they were before it waited for the locks
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id, p.user_id, COALESCE(r.rating, $3), COALESCE(r.wins, 0), COALESCE(r.losses, 0)
		FROM players p
		LEFT JOIN ratings r ON r.user_id = p.user_id AND r.kind = $2
		WHERE p.id = ANY($1) AND p.user_id IS NOT NULL
		ORDER BY p.user_id`, pq.Array(playerIDs), kind, rating.DefaultRating)
	if err != nil {
		return nil, fmt.Errorf("load ratings: %w", err)
	}
	defer rows.Close()

	var found []participant
	for rows.Next() {
		var p participant
		if err := rows.Scan(&p.playerID, &p.userID, &p.stats.Rating, &p.stats.Wins, &p.stats.Losses); err != nil {
			return nil, fmt.Errorf("scan rating: %w", err)
		}
		found = append(found, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ratings: %w", err)
	}
	return found, nil
}
