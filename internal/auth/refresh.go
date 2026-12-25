// Package auth — opaque refresh token storage.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/Mupk0/cardsGo/internal/util"
	"github.com/google/uuid"
)

// replacedTokenTTL is how long a refresh token still works after it was exchanged for a new one: if the
// response is lost on a bad connection, the client has only the old token and must be able to repeat.
const replacedTokenTTL = time.Minute

// ErrInvalidRefreshToken means that the client has to sign in again.
var ErrInvalidRefreshToken = errors.New("invalid refresh token")

// execer is a connection pool or a transaction.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func hashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// CreateRefreshToken inserts a new refresh token and returns the raw secret (show once to client).
func (a *Accounts) CreateRefreshToken(ctx context.Context, userID string) (raw string, err error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	return a.insertRefreshToken(ctx, a.conn, userID)
}

func (a *Accounts) insertRefreshToken(ctx context.Context, e execer, userID string) (raw string, err error) {
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", fmt.Errorf("refresh token entropy: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(rawBytes)
	_, err = e.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		uuid.New().String(), userID, hashRefreshToken(raw), time.Now().UTC().Add(a.refreshTTL),
	)
	if err != nil {
		return "", fmt.Errorf("insert refresh token: %w", err)
	}
	return raw, nil
}

// RotateRefreshToken validates raw and issues a new refresh token (rotation). The old one expires
// replacedTokenTTL after its first use; using it again does not prolong that.
func (a *Accounts) RotateRefreshToken(ctx context.Context, raw string) (userID string, newRaw string, err error) {
	if raw == "" {
		return "", "", fmt.Errorf("%w: empty", ErrInvalidRefreshToken)
	}
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()

	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback() }()

	var uid string
	var exp time.Time
	err = tx.QueryRowContext(ctx,
		`UPDATE refresh_tokens SET expires_at = LEAST(expires_at, $2) WHERE token_hash = $1 RETURNING user_id, expires_at`,
		hashRefreshToken(raw), time.Now().UTC().Add(replacedTokenTTL),
	).Scan(&uid, &exp)
	if err == sql.ErrNoRows {
		return "", "", fmt.Errorf("%w: unknown or revoked", ErrInvalidRefreshToken)
	}
	if err != nil {
		return "", "", fmt.Errorf("refresh token lookup: %w", err)
	}
	if time.Now().UTC().After(exp) {
		return "", "", fmt.Errorf("%w: expired", ErrInvalidRefreshToken)
	}

	newRaw, err = a.insertRefreshToken(ctx, tx, uid)
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return uid, newRaw, nil
}

// RevokeAllRefreshTokensForUser removes all refresh tokens of a user.
func (a *Accounts) RevokeAllRefreshTokensForUser(ctx context.Context, userID string) error {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	_, err := a.conn.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE user_id = $1`, userID)
	return err
}

// EndSession ends the session of a refresh token: all refresh and access tokens of the user are revoked,
// because the replaced refresh tokens may still be valid. It returns "" if the token is unknown or expired:
// it has been replaced, revoked or ended by a newer login.
func (a *Accounts) EndSession(ctx context.Context, raw string) (userID string, err error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	userID, _, err = a.changeSession(ctx, `WITH t AS (
			SELECT user_id FROM refresh_tokens WHERE token_hash = $1 AND expires_at > $2
		), d AS (
			DELETE FROM refresh_tokens USING t WHERE refresh_tokens.user_id = t.user_id
		), u AS (
			UPDATE users SET auth_session_id = auth_session_id + 1, updated_at = now() FROM t WHERE users.id = t.user_id
			RETURNING users.id, users.auth_session_id
		)`+notifySession, hashRefreshToken(raw), time.Now().UTC())
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("end session: %w", err)
	}
	return userID, nil
}

func (a *Accounts) cleanupExpiredRefreshTokens(ctx context.Context) {
	n, err := a.DeleteExpiredRefreshTokens(ctx)
	if err != nil {
		util.LogWarn("Could not delete expired refresh tokens", "error", err)
		return
	}
	if n > 0 {
		util.LogInfo("Deleted expired refresh tokens", "count", n)
	}
}

// DeleteExpiredRefreshTokens removes refresh tokens that can no longer be used and returns their number.
func (a *Accounts) DeleteExpiredRefreshTokens(ctx context.Context) (int64, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	res, err := a.conn.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, time.Now().UTC())
	if err != nil {
		return 0, fmt.Errorf("delete expired refresh tokens: %w", err)
	}
	return res.RowsAffected()
}
