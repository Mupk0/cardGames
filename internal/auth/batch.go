// Package auth provides batched database operations for improved performance.
package auth

import (
	"database/sql"
	"fmt"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
)

// UserStatUpdate updates win/loss statistics for multiple users in a single database operation.
// This is more efficient than calling IncrementWin/IncrementLoss individually for each user.
// The updates map should contain userID -> update struct with wins and losses to add.
type UserStatUpdate struct {
	Wins         int // Number of wins to add (can be negative)
	Losses       int // Number of losses to add (can be negative)
	RatingDelta  int // Added to rating after clamp at floor (Elo); zero if unchanged
}

// BatchUpdateUserStats performs batched updates of user statistics.
// It uses a single SQL statement with CASE expressions to update multiple users at once.
func BatchUpdateUserStats(dbConn *sql.DB, updates map[string]UserStatUpdate) error {
	if len(updates) == 0 {
		return nil // Nothing to update
	}

	ctx, cancel := db.WithTimeout()
	defer cancel()

	// Build the SQL query using VALUES clause for efficient batch updates
	// This is more efficient than multiple individual UPDATE statements
	// We'll use PostgresSQL's UPDATE ... FROM VALUES approach

	// Build VALUES clause for the update
	var values []string
	var args []interface{}
	argIndex := 1

	for userID, update := range updates {
		// Cast values explicitly in VALUES clause to avoid type inference issues
		values = append(values, fmt.Sprintf("($%d::TEXT, $%d::INTEGER, $%d::INTEGER, $%d::INTEGER)", argIndex, argIndex+1, argIndex+2, argIndex+3))
		args = append(args, userID, update.Wins, update.Losses, update.RatingDelta)
		argIndex += 4
	}

	// Use PostgresSQL's UPDATE ... FROM VALUES approach for efficient batch updates
	// Cast values explicitly in VALUES clause to ensure correct types
	query := fmt.Sprintf(`
		UPDATE users 
		SET 
			wins = users.wins + v.wins,
			losses = users.losses + v.losses,
			rating = GREATEST(100, users.rating + v.rating_delta),
			updated_at = now()
		FROM (VALUES %s) AS v(user_id, wins, losses, rating_delta)
		WHERE users.id = v.user_id
	`, joinStrings(values, ", "))

	// Execute the batched update
	_, err := dbConn.ExecContext(ctx, query, args...)
	if err != nil {
		util.LogError("Error in batch update user stats", err, "user_count", len(updates))
		return fmt.Errorf("batch update user stats (user_count=%d): %w", len(updates), err)
	}

	// Invalidate cache for all updated users
	for userID := range updates {
		InvalidateUserCache(userID)
	}

	util.LogInfo("Batched user stats update completed", "user_count", len(updates))
	return nil
}

// joinStrings joins a slice of strings with a separator.
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}
