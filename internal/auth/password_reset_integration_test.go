//go:build integration

package auth

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// requestReset returns the secret from the letter to the user.
func requestReset(t *testing.T, userID string) string {
	t.Helper()
	user, err := testAccounts.GetUserByID(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandlers(testAccounts, testJWT, CookieOptions{})
	box, wait := enableReset(h)
	if code, msg, _ := post(t, h.ForgotPassword, toJSON(map[string]string{"email": *user.Email})); code != http.StatusOK {
		t.Fatalf("forgot: %d %s", code, msg)
	}
	wait()
	_, rest, _ := strings.Cut((<-box.letters).Body, "#reset=")
	raw, _, _ := strings.Cut(rest, "\n")
	return raw
}

func resetPassword(t *testing.T, raw, password string) (int, string, session) {
	t.Helper()
	return post(t, testHandlers.ResetPassword, toJSON(map[string]string{"token": raw, "password": password}))
}

func TestPasswordReset(t *testing.T) {
	const newPassword = "another-password"
	s, other := register(t), register(t)
	if err := accessError(s.Token); err != nil { // fills the cache
		t.Fatal(err)
	}
	outdated := requestReset(t, s.UserID)
	raw := requestReset(t, s.UserID)

	if code, _, _ := resetPassword(t, outdated, newPassword); code != http.StatusBadRequest {
		t.Errorf("the link replaced by a newer one: %d", code)
	}
	if code, _, _ := resetPassword(t, raw, "short"); code != http.StatusBadRequest {
		t.Errorf("short password: %d", code)
	}
	if err := accessError(s.Token); err != nil {
		t.Errorf("a failed reset ended the session: %v", err)
	}
	if code, msg, got := resetPassword(t, raw, newPassword); code != http.StatusOK || got.Username != s.Username {
		t.Fatalf("reset: %d %s, %+v", code, msg, got)
	}

	if accessError(s.Token) == nil {
		t.Error("the access token works after the reset")
	}
	if code, _, _ := refresh(t, s.RefreshToken); code != http.StatusUnauthorized {
		t.Errorf("the refresh token after the reset: %d", code)
	}
	if code, _, _ := login(t, s.Username, testPassword); code != http.StatusUnauthorized {
		t.Errorf("the old password: %d", code)
	}
	if code, msg, _ := login(t, s.Username, newPassword); code != http.StatusOK {
		t.Errorf("the new password: %d %s", code, msg)
	}
	if code, _, _ := resetPassword(t, raw, testPassword); code != http.StatusBadRequest {
		t.Errorf("the used link: %d", code)
	}
	if err := accessError(other.Token); err != nil {
		t.Errorf("the session of another player has ended: %v", err)
	}
}

func TestPasswordResetExpires(t *testing.T) {
	s := register(t)
	raw := requestReset(t, s.UserID)
	if _, err := testAccounts.conn.Exec(`UPDATE password_resets SET expires_at = $2 WHERE user_id = $1`,
		s.UserID, time.Now().UTC().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := resetPassword(t, raw, "another-password"); code != http.StatusBadRequest {
		t.Errorf("expired link: %d", code)
	}
	testAccounts.cleanupExpiredPasswordResets(t.Context())
	var n int
	if err := testAccounts.conn.QueryRow(`SELECT count(*) FROM password_resets WHERE user_id = $1`, s.UserID).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d expired rows are left, %v", n, err)
	}
}

func TestPasswordResetSecretIsStoredHashed(t *testing.T) {
	s := register(t)
	raw := requestReset(t, s.UserID)
	var stored string
	if err := testAccounts.conn.QueryRow(`SELECT token_hash FROM password_resets WHERE user_id = $1`, s.UserID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != hashToken(raw) {
		t.Errorf("stored %q", stored)
	}
}

func TestPasswordResetWorksOnce(t *testing.T) {
	s := register(t)
	raw := requestReset(t, s.UserID)
	codes := make([]int, 5)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i], _ = call(testHandlers.ResetPassword, toJSON(map[string]string{"token": raw, "password": "another-password"}))
		})
	}
	wg.Wait()
	ok := 0
	for _, code := range codes {
		if code == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Errorf("codes %v, want one 200", codes)
	}
}
