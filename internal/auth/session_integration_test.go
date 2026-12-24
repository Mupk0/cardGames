//go:build integration

package auth

import (
	"context"
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/db"
)

func TestSessionCheckIsCached(t *testing.T) {
	s := register(t)
	if err := accessError(s.Token); err != nil {
		t.Fatal(err)
	}
	// A change made behind the server's back is not seen until the cache expires: no query is made.
	if _, err := db.Conn.Exec(`UPDATE users SET auth_session_id = auth_session_id + 5 WHERE id = $1`, s.UserID); err != nil {
		t.Fatal(err)
	}
	if err := accessError(s.Token); err != nil {
		t.Errorf("the cached session was not used: %v", err)
	}
	cache := getCache()
	cache.mu.Lock()
	entry := cache.sessions[s.UserID]
	entry.expiresAt = time.Now().Add(-time.Second)
	cache.sessions[s.UserID] = entry
	cache.mu.Unlock()
	if accessError(s.Token) == nil {
		t.Error("the expired cache entry was used")
	}
}

func TestLoginReplacesCachedSessionAtOnce(t *testing.T) {
	s := register(t)
	if err := accessError(s.Token); err != nil { // fills the cache
		t.Fatal(err)
	}
	old, _ := getCache().getSession(s.UserID)
	code, msg, renewed := login(t, s.Username, testPassword)
	if code != 200 {
		t.Fatalf("login: %d %s", code, msg)
	}
	// A check that read the old id before the login finishes only now.
	getCache().setSession(s.UserID, old)
	if accessError(s.Token) == nil {
		t.Error("the replaced session is still accepted")
	}
	if err := accessError(renewed.Token); err != nil {
		t.Errorf("the new session is rejected: %v", err)
	}
}

func TestDeleteExpiredRefreshTokens(t *testing.T) {
	expired, valid := register(t), register(t)
	if _, err := db.Conn.Exec(`UPDATE refresh_tokens SET expires_at = $2 WHERE user_id = $1`,
		expired.UserID, time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, err := DeleteExpiredRefreshTokens(context.Background(), db.Conn); err != nil || n < 1 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	if n := countRefreshTokens(t, expired.UserID); n != 0 {
		t.Errorf("%d expired tokens are left", n)
	}
	if n := countRefreshTokens(t, valid.UserID); n != 1 {
		t.Errorf("valid tokens = %d, want 1", n)
	}
}

func TestRefreshTokenHashIsUnique(t *testing.T) {
	s := register(t)
	_, err := db.Conn.Exec(`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at)
		SELECT id || '-copy', user_id, token_hash, expires_at FROM refresh_tokens WHERE user_id = $1`, s.UserID)
	if err == nil {
		t.Error("a second token with the same hash was accepted")
	}
}
