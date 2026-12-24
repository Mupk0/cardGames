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

	"github.com/google/uuid"
)

// ErrInvalidRefreshToken means that the client has to sign in again.
var ErrInvalidRefreshToken = errors.New("invalid refresh token")

var refreshTokenTTL = 168 * time.Hour

// InitRefreshTTL sets refresh token lifetime for newly issued tokens.
func InitRefreshTTL(d time.Duration) {
	if d > 0 {
		refreshTokenTTL = d
	}
}

// RefreshTokenTTL returns the configured refresh token lifetime.
func RefreshTokenTTL() time.Duration {
	return refreshTokenTTL
}

// CreateRefreshToken inserts a new refresh token and returns the raw secret (show once to client).
func CreateRefreshToken(ctx context.Context, db *sql.DB, userID string) (raw string, err error) {
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", fmt.Errorf("refresh token entropy: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(rawBytes)
	sum := sha256.Sum256([]byte(raw))
	hashHex := hex.EncodeToString(sum[:])

	id := uuid.New().String()
	expires := time.Now().UTC().Add(refreshTokenTTL)

	_, err = db.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		id, userID, hashHex, expires,
	)
	if err != nil {
		return "", fmt.Errorf("insert refresh token: %w", err)
	}
	return raw, nil
}

// RotateRefreshToken validates raw, deletes that row, and issues a new refresh token (rotation).
func RotateRefreshToken(ctx context.Context, db *sql.DB, raw string) (userID string, newRaw string, err error) {
	if raw == "" {
		return "", "", fmt.Errorf("%w: empty", ErrInvalidRefreshToken)
	}
	sum := sha256.Sum256([]byte(raw))
	hashHex := hex.EncodeToString(sum[:])

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback() }()

	var uid string
	var exp time.Time
	err = tx.QueryRowContext(ctx,
		`DELETE FROM refresh_tokens WHERE token_hash = $1 RETURNING user_id, expires_at`,
		hashHex,
	).Scan(&uid, &exp)
	if err == sql.ErrNoRows {
		return "", "", fmt.Errorf("%w: unknown or already used", ErrInvalidRefreshToken)
	}
	if err != nil {
		return "", "", fmt.Errorf("refresh token lookup: %w", err)
	}
	if time.Now().UTC().After(exp) {
		return "", "", fmt.Errorf("%w: expired", ErrInvalidRefreshToken)
	}

	newRaw, err = createRefreshTokenTx(ctx, tx, uid)
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return uid, newRaw, nil
}

func createRefreshTokenTx(ctx context.Context, tx *sql.Tx, userID string) (raw string, err error) {
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(rawBytes)
	sum := sha256.Sum256([]byte(raw))
	hashHex := hex.EncodeToString(sum[:])
	id := uuid.New().String()
	expires := time.Now().UTC().Add(refreshTokenTTL)
	_, err = tx.ExecContext(ctx,
		`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		id, userID, hashHex, expires,
	)
	if err != nil {
		return "", fmt.Errorf("insert refresh token: %w", err)
	}
	return raw, nil
}

// RevokeAllRefreshTokensForUser removes all refresh tokens for a user (e.g. password change — optional).
func RevokeAllRefreshTokensForUser(ctx context.Context, db *sql.DB, userID string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE user_id = $1`, userID)
	return err
}

// DeleteRefreshToken revokes one refresh token. An unknown token is not an error.
func DeleteRefreshToken(ctx context.Context, db *sql.DB, raw string) error {
	sum := sha256.Sum256([]byte(raw))
	if _, err := db.ExecContext(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1`, hex.EncodeToString(sum[:])); err != nil {
		return fmt.Errorf("delete refresh token: %w", err)
	}
	return nil
}
