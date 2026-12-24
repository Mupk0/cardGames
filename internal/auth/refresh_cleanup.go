package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
)

const refreshCleanupInterval = time.Hour

// StartRefreshTokenCleanup deletes expired refresh tokens now and then every hour until ctx is cancelled.
// Without it the tokens of users who never come back would stay in the table forever.
func StartRefreshTokenCleanup(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(refreshCleanupInterval)
		defer ticker.Stop()
		for {
			cleanupExpiredRefreshTokens(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func cleanupExpiredRefreshTokens(ctx context.Context) {
	n, err := DeleteExpiredRefreshTokens(ctx, db.Conn)
	if err != nil {
		util.LogWarn("Could not delete expired refresh tokens", "error", err)
		return
	}
	if n > 0 {
		util.LogInfo("Deleted expired refresh tokens", "count", n)
	}
}

// DeleteExpiredRefreshTokens removes refresh tokens that can no longer be used and returns their number.
func DeleteExpiredRefreshTokens(ctx context.Context, dbConn *sql.DB) (int64, error) {
	res, err := dbConn.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, time.Now().UTC())
	if err != nil {
		return 0, fmt.Errorf("delete expired refresh tokens: %w", err)
	}
	return res.RowsAffected()
}
