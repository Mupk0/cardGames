package auth

import (
	"context"
	"database/sql"
	"fmt"
)

// BumpAuthSessionID increments the user's auth session counter (invalidates older JWTs) and returns the new value.
func BumpAuthSessionID(ctx context.Context, dbConn *sql.DB, userID string) (int64, error) {
	var sid int64
	err := dbConn.QueryRowContext(ctx,
		`UPDATE users SET auth_session_id = auth_session_id + 1, updated_at = now() WHERE id = $1 RETURNING auth_session_id`,
		userID,
	).Scan(&sid)
	if err != nil {
		return 0, fmt.Errorf("bump auth session: %w", err)
	}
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

// ValidateAccessSession returns an error if claimSessionID does not match the stored session id for the user.
func ValidateAccessSession(ctx context.Context, dbConn *sql.DB, userID string, claimSessionID int64) error {
	current, err := GetAuthSessionID(ctx, dbConn, userID)
	if err != nil {
		return err
	}
	if current != claimSessionID {
		return fmt.Errorf("access token session mismatch")
	}
	return nil
}
