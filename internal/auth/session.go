package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// sessionCacheTTL limits how long a replaced session is accepted if auth_session_id was changed outside
// of this process. A login handled by this process takes effect at once.
const sessionCacheTTL = 30 * time.Second

// BumpAuthSessionID increments the user's auth session counter (invalidates older JWTs) and returns the new value.
func BumpAuthSessionID(ctx context.Context, dbConn *sql.DB, userID string) (int64, error) {
	var sid int64
	err := dbConn.QueryRowContext(ctx,
		`UPDATE users SET auth_session_id = auth_session_id + 1, updated_at = now() WHERE id = $1 RETURNING auth_session_id`,
		userID,
	).Scan(&sid)
	if err != nil {
		getCache().removeSession(userID) // the update may have been applied anyway
		return 0, fmt.Errorf("bump auth session: %w", err)
	}
	getCache().setSession(userID, sid)
	InvalidateUserCache(userID)
	return sid, nil
}

// GetAuthSessionID returns the current auth_session_id for the user from the database.
func GetAuthSessionID(ctx context.Context, dbConn *sql.DB, userID string) (int64, error) {
	var sid int64
	err := dbConn.QueryRowContext(ctx, `SELECT auth_session_id FROM users WHERE id = $1`, userID).Scan(&sid)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("user not found")
		}
		return 0, fmt.Errorf("get auth session id: %w", err)
	}
	return sid, nil
}

// ValidateAccessSession returns an error if claimSessionID does not match the current session id of the user.
// It is called for every WebSocket message, so the id is cached.
func ValidateAccessSession(ctx context.Context, dbConn *sql.DB, userID string, claimSessionID int64) error {
	cache := getCache()
	current, found := cache.getSession(userID)
	if !found {
		var err error
		if current, err = GetAuthSessionID(ctx, dbConn, userID); err != nil {
			return err
		}
		cache.setSession(userID, current)
	}
	if current != claimSessionID {
		return fmt.Errorf("access token session mismatch")
	}
	return nil
}
