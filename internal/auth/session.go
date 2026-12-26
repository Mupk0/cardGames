package auth

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// sessionCacheTTL limits how long a session that has ended is accepted if this process was not told
// about it: auth_session_id was changed by hand, or the connection of ListenSessions is broken.
const sessionCacheTTL = 30 * time.Second

// sessionsChannel is the PostgreSQL channel for "<user id> <new session id>", see ListenSessions.
const sessionsChannel = "cardsgo_sessions"

// notifySession completes a query whose CTE "u" returns the changed id and auth_session_id of a user.
const notifySession = ` SELECT id, auth_session_id, pg_notify('` + sessionsChannel + `', id || ' ' || auth_session_id)::text FROM u`

// BumpAuthSessionID increments the user's auth session counter (invalidates older JWTs) and returns the new value.
func (a *Accounts) BumpAuthSessionID(ctx context.Context, userID string) (int64, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	_, sid, err := a.changeSession(ctx, `WITH u AS (
			UPDATE users SET auth_session_id = auth_session_id + 1, updated_at = now() WHERE id = $1
			RETURNING id, auth_session_id
		)`+notifySession, userID)
	if err != nil {
		a.cache.removeSession(userID) // the update may have been applied anyway
		return 0, fmt.Errorf("bump auth session: %w", err)
	}
	return sid, nil
}

// changeSession executes a query that ends with notifySession and updates the cache.
func (a *Accounts) changeSession(ctx context.Context, query string, args ...any) (userID string, sid int64, err error) {
	var notified sql.NullString
	if err := a.conn.QueryRowContext(ctx, query, args...).Scan(&userID, &sid, &notified); err != nil {
		return "", 0, err
	}
	a.cache.setSession(userID, sid)
	a.InvalidateUserCache(userID)
	return userID, sid, nil
}

// GetAuthSessionID returns the current auth_session_id for the user from the database.
func (a *Accounts) GetAuthSessionID(ctx context.Context, userID string) (int64, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	var sid int64
	err := a.conn.QueryRowContext(ctx, `SELECT auth_session_id FROM users WHERE id = $1`, userID).Scan(&sid)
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
func (a *Accounts) ValidateAccessSession(ctx context.Context, userID string, claimSessionID int64) error {
	current, found := a.cache.getSession(userID)
	// Ids only grow: a newer one in the token means a login in another process, not yet known here
	if !found || current < claimSessionID {
		var err error
		if current, err = a.GetAuthSessionID(ctx, userID); err != nil {
			return err
		}
		a.cache.setSession(userID, current)
	}
	if current != claimSessionID {
		return fmt.Errorf("access token session mismatch")
	}
	return nil
}
