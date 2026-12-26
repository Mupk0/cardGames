//go:build integration

package auth

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestSessionCheckIsCached(t *testing.T) {
	s := register(t)
	if err := accessError(s.Token); err != nil {
		t.Fatal(err)
	}
	// A change made behind the server's back is not seen until the cache expires: no query is made.
	if _, err := testAccounts.conn.Exec(`UPDATE users SET auth_session_id = auth_session_id + 5 WHERE id = $1`, s.UserID); err != nil {
		t.Fatal(err)
	}
	if err := accessError(s.Token); err != nil {
		t.Errorf("the cached session was not used: %v", err)
	}
	cache := testAccounts.cache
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
	old, _ := testAccounts.cache.getSession(s.UserID)
	code, msg, renewed := login(t, s.Username, testPassword)
	if code != 200 {
		t.Fatalf("login: %d %s", code, msg)
	}
	// A check that read the old id before the login finishes only now.
	testAccounts.cache.setSession(s.UserID, old)
	if accessError(s.Token) == nil {
		t.Error("the replaced session is still accepted")
	}
	if err := accessError(renewed.Token); err != nil {
		t.Errorf("the new session is rejected: %v", err)
	}
}

// The token of a login in another process can arrive before the notification about it.
func TestNewerSessionThanCachedIsReadAgain(t *testing.T) {
	s := register(t)
	if err := accessError(s.Token); err != nil { // fills the cache
		t.Fatal(err)
	}
	old, _ := testAccounts.cache.getSession(s.UserID)
	_, _, renewed := login(t, s.Username, testPassword)
	testAccounts.cache.removeSession(s.UserID)
	testAccounts.cache.setSession(s.UserID, old) // as if the login were not known here
	if err := accessError(renewed.Token); err != nil {
		t.Errorf("the new session is rejected: %v", err)
	}
	if accessError(s.Token) == nil {
		t.Error("the replaced session is still accepted")
	}
}

func TestDeleteExpiredRefreshTokens(t *testing.T) {
	expired, valid := register(t), register(t)
	if _, err := testAccounts.conn.Exec(`UPDATE refresh_tokens SET expires_at = $2 WHERE user_id = $1`,
		expired.UserID, time.Now().UTC().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, err := testAccounts.DeleteExpiredRefreshTokens(context.Background()); err != nil || n < 1 {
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
	_, err := testAccounts.conn.Exec(`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at)
		SELECT id || '-copy', user_id, token_hash, expires_at FROM refresh_tokens WHERE user_id = $1`, s.UserID)
	if err == nil {
		t.Error("a second token with the same hash was accepted")
	}
}

// TestSessionEndsInOtherProcesses uses two Accounts with their own caches, like two servers.
func TestSessionEndsInOtherProcesses(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	other := NewAccounts(testAccounts.db, 0)
	stopped := make(chan struct{})
	go func() { other.ListenSessions(ctx, os.Getenv("DATABASE_URL")); close(stopped) }()
	check := func(token string) error {
		claims, err := testJWT.ValidateToken(token)
		if err != nil {
			t.Fatal(err)
		}
		return other.ValidateAccessSession(context.Background(), claims.UserID, claims.AuthSessionID)
	}
	ends := func(token, what string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); check(token) == nil; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the session is still valid in the other process after %s", what)
			}
		}
	}

	s := register(t)
	// The listener has started once a notification arrives.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := testAccounts.conn.Exec(`SELECT pg_notify('` + sessionsChannel + `', 'probe 1')`); err != nil {
			t.Fatal(err)
		}
		if _, ok := other.cache.getSession("probe"); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not listening")
		}
	}
	if err := check(s.Token); err != nil { // now cached for 30 seconds
		t.Fatal(err)
	}
	_, _, renewed := login(t, s.Username, testPassword)
	ends(s.Token, "a login")
	if err := check(renewed.Token); err != nil {
		t.Fatal(err)
	}
	post(t, testHandlers.Logout, toJSON(map[string]string{"refresh_token": renewed.RefreshToken}))
	ends(renewed.Token, "a logout")

	// A change made while the connection is broken is noticed when it is restored.
	_, _, last := login(t, s.Username, testPassword)
	if err := check(last.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := testAccounts.conn.Exec(`UPDATE users SET auth_session_id = auth_session_id + 1 WHERE id = $1`, s.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := testAccounts.conn.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE query LIKE 'LISTEN%' AND datname = current_database() AND pid <> pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	ends(last.Token, "the connection was restored")

	stop()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Error("the listener did not stop")
	}
}
