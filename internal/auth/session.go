package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// sessionCacheTTL limits how long a session that has ended is accepted if this process was not told
// about it: auth_session_id was changed by hand, or the connection of ListenSessions is broken.
const sessionCacheTTL = 30 * time.Second

// sessionsChannel is the PostgreSQL channel for "<user id> <new session id>", see ListenSessions.
const sessionsChannel = "cardsgo_sessions"

// StartSession ends the session of a user who has just signed in and starts a new one. It returns its number for
// the access token and its first refresh token. The user is the one from AuthenticateUser: if the password has
// changed since it was checked, the error is ErrInvalidCredentials.
func (a *Accounts) StartSession(ctx context.Context, user *User) (sid int64, refresh string, err error) {
	_, sid, err = a.changeSession(ctx, func(ctx context.Context, tx *sql.Tx) (string, int64, error) {
		sid, err := nextSession(ctx, tx, `UPDATE users SET auth_session_id = auth_session_id + 1, updated_at = now()
			WHERE id = $1 AND password_hash = $2 RETURNING auth_session_id`, user.ID, user.PasswordHash)
		if errors.Is(err, sql.ErrNoRows) {
			return "", 0, ErrInvalidCredentials
		}
		if err != nil {
			return user.ID, 0, err
		}
		refresh, err = a.insertRefreshToken(ctx, tx, user.ID)
		return user.ID, sid, err
	})
	if err != nil {
		return 0, "", fmt.Errorf("start session: %w", err)
	}
	return sid, refresh, nil
}

// changeSession runs change in a transaction and updates the cache. change returns the user as soon as it is known.
//
// Everything that creates or revokes refresh tokens of an existing session must first lock the row of the user,
// and only then read or delete the tokens in another statement: a statement does not see what was committed after
// its start, so a token issued at the same moment would survive.
func (a *Accounts) changeSession(ctx context.Context, change func(context.Context, *sql.Tx) (userID string, sid int64, err error)) (userID string, sid int64, err error) {
	err = a.inTx(ctx, func(ctx context.Context, tx *sql.Tx) (err error) {
		userID, sid, err = change(ctx, tx)
		return err
	})
	if err != nil {
		if userID != "" {
			a.cache.removeSession(userID) // the change may have been applied anyway
		}
		return "", 0, err
	}
	if userID != "" {
		a.cache.setSession(userID, sid)
		a.InvalidateUserCache(userID)
	}
	return userID, sid, nil
}

// inTx commits what fn has done unless it returns an error.
func (a *Accounts) inTx(ctx context.Context, fn func(context.Context, *sql.Tx) error) error {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// nextSession executes an update of the user $1 that returns the new auth_session_id. It revokes the refresh
// tokens of the user and tells other processes about the change.
func nextSession(ctx context.Context, tx *sql.Tx, update, userID string, args ...any) (sid int64, err error) {
	if err := tx.QueryRowContext(ctx, update, append([]any{userID}, args...)...).Scan(&sid); err != nil {
		return 0, fmt.Errorf("change auth session: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE user_id = $1`, userID); err != nil {
		return 0, fmt.Errorf("revoke refresh tokens: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_notify($1, $2)`, sessionsChannel, fmt.Sprintf("%s %d", userID, sid)); err != nil {
		return 0, fmt.Errorf("notify about the session: %w", err)
	}
	return sid, nil
}

// ErrSessionEnded means that the user has logged out or signed in elsewhere, or does not exist any more. Other errors of
// ValidateAccessSession say nothing about the session: the database did not answer.
var ErrSessionEnded = errors.New("the session has ended")

// GetAuthSessionID returns the current auth_session_id for the user from the database.
func (a *Accounts) GetAuthSessionID(ctx context.Context, userID string) (int64, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	var sid int64
	err := a.conn.QueryRowContext(ctx, `SELECT auth_session_id FROM users WHERE id = $1`, userID).Scan(&sid)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("get auth session id: %w", errUserNotFound)
		}
		return 0, fmt.Errorf("get auth session id: %w", err)
	}
	return sid, nil
}

// ValidateAccessSession returns ErrSessionEnded if claimSessionID does not match the current session id of the user.
// It is called for every WebSocket message, so the id is cached.
func (a *Accounts) ValidateAccessSession(ctx context.Context, userID string, claimSessionID int64) error {
	current, found := a.cache.getSession(userID)
	// Ids only grow: a newer one in the token means a login in another process, not yet known here
	if !found || current < claimSessionID {
		var err error
		if current, err = a.GetAuthSessionID(ctx, userID); errors.Is(err, errUserNotFound) {
			return ErrSessionEnded
		} else if err != nil {
			return err
		}
		a.cache.setSession(userID, current)
	}
	if current != claimSessionID {
		return ErrSessionEnded
	}
	return nil
}
