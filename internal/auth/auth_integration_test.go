//go:build integration

package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/google/uuid"
)

const testPassword = "correct-password"

var (
	testAccounts *Accounts
	testHandlers *Handlers
)

func init() {
	setUpDatabase = func() {
		database, err := db.Open(context.Background(), os.Getenv("DATABASE_URL"), db.Options{MaxOpenConns: 10, MaxIdleConns: 10})
		if err != nil {
			panic(err)
		}
		testAccounts = NewAccounts(database, 0)
		testHandlers = NewHandlers(testAccounts, testJWT, CookieOptions{})
	}
}

type session struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	UserID       string `json:"user_id"`
	Username     string `json:"username"`
}

// post calls the handler with a raw JSON body and returns the status, the error message and the session.
func post(t *testing.T, h http.HandlerFunc, body string) (int, string, session) {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	var resp struct {
		Status, Message string
		Data            session
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response %q: %v", rec.Body, err)
	}
	if ok := rec.Code < 300; ok != (resp.Status == "ok") {
		t.Errorf("code %d with status %q", rec.Code, resp.Status)
	}
	return rec.Code, resp.Message, resp.Data
}

func toJSON(fields map[string]string) string {
	b, _ := json.Marshal(fields)
	return string(b)
}

func newUsername() string {
	return "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
}

func newEmail() string { return newUsername() + "@example.com" }

// register creates an account that is deleted after the test.
func register(t *testing.T) session {
	t.Helper()
	code, msg, s := post(t, testHandlers.Register, toJSON(map[string]string{"username": newUsername(), "email": newEmail(), "password": testPassword}))
	if code != http.StatusCreated {
		t.Fatalf("register: %d %s", code, msg)
	}
	t.Cleanup(func() { _, _ = testAccounts.conn.Exec(`DELETE FROM users WHERE id = $1`, s.UserID) })
	return s
}

func login(t *testing.T, username, password string) (int, string, session) {
	t.Helper()
	return post(t, testHandlers.Login, toJSON(map[string]string{"username": username, "password": password}))
}

func refresh(t *testing.T, token string) (int, string, session) {
	t.Helper()
	return post(t, testHandlers.Refresh, toJSON(map[string]string{"refresh_token": token}))
}

// accessError checks an access token the way the WebSocket handler does.
func accessError(token string) error {
	claims, err := testJWT.ValidateToken(token)
	if err != nil {
		return err
	}
	return testAccounts.ValidateAccessSession(context.Background(), claims.UserID, claims.AuthSessionID)
}

func countRefreshTokens(t *testing.T, userID string) (n int) {
	t.Helper()
	if err := testAccounts.conn.QueryRow(`SELECT count(*) FROM refresh_tokens WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRegister(t *testing.T) {
	s := register(t)
	if err := accessError(s.Token); err != nil {
		t.Errorf("access token rejected: %v", err)
	}
	if code, msg, _ := refresh(t, s.RefreshToken); code != http.StatusOK {
		t.Errorf("refresh token rejected: %d %s", code, msg)
	}
	user, err := testAccounts.GetUserByID(t.Context(), s.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if user.Username != s.Username || user.Rating != 1500 || user.Wins != 0 || user.Losses != 0 {
		t.Errorf("unexpected user: %+v", user)
	}
	if strings.Contains(user.PasswordHash, testPassword) || !CheckPasswordHash(testPassword, user.PasswordHash) {
		t.Error("the password must be stored as a bcrypt hash")
	}
}

func TestRegisterRejectsInvalidData(t *testing.T) {
	taken := register(t)
	tests := []struct{ name, body, wantMsg string }{
		{"not JSON", `{`, "must be JSON"},
		{"no username", toJSON(map[string]string{"password": testPassword}), "enter a username"},
		{"short username", toJSON(map[string]string{"username": "ab", "password": testPassword}), "at least 3"},
		{"forbidden characters", toJSON(map[string]string{"username": "a'; --", "password": testPassword}), "only contain"},
		{"no email", toJSON(map[string]string{"username": newUsername(), "password": testPassword}), "enter an email"},
		{"blank email", toJSON(map[string]string{"username": newUsername(), "email": "  ", "password": testPassword}), "enter an email"},
		{"wrong email", toJSON(map[string]string{"username": newUsername(), "email": "user@", "password": testPassword}), "enter a valid email"},
		{"short password", toJSON(map[string]string{"username": newUsername(), "email": newEmail(), "password": "123"}), "password must be at least"},
		{"taken username", toJSON(map[string]string{"username": taken.Username, "email": newEmail(), "password": testPassword}), "already taken"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, msg, s := post(t, testHandlers.Register, tt.body)
			if code != http.StatusBadRequest || !strings.Contains(msg, tt.wantMsg) || s.Token != "" {
				t.Errorf("got %d %q, want 400 with %q", code, msg, tt.wantMsg)
			}
		})
	}
}

func TestUsernameIsTrimmed(t *testing.T) {
	name := newUsername()
	code, msg, s := post(t, testHandlers.Register, toJSON(map[string]string{"username": " " + name + "\t", "email": newEmail(), "password": testPassword}))
	if code != http.StatusCreated {
		t.Fatalf("register: %d %s", code, msg)
	}
	t.Cleanup(func() { _, _ = testAccounts.conn.Exec(`DELETE FROM users WHERE id = $1`, s.UserID) })
	if s.Username != name {
		t.Errorf("username = %q, want %q", s.Username, name)
	}
	if code, msg, _ := post(t, testHandlers.Register, toJSON(map[string]string{"username": name + " ", "email": newEmail(), "password": testPassword})); code != http.StatusBadRequest || !strings.Contains(msg, "username is already taken") {
		t.Errorf("look-alike name: %d %q", code, msg)
	}
	for _, username := range []string{name, " " + name + " "} {
		if code, _, got := login(t, username, testPassword); code != http.StatusOK || got.UserID != s.UserID {
			t.Errorf("login as %q: %d", username, code)
		}
	}
}

func TestRegisterEmail(t *testing.T) {
	email := newEmail()
	registerWith := func(email string) (int, string, session) {
		t.Helper()
		code, msg, s := post(t, testHandlers.Register, toJSON(map[string]string{"username": newUsername(), "email": email, "password": testPassword}))
		t.Cleanup(func() { _, _ = testAccounts.conn.Exec(`DELETE FROM users WHERE id = $1`, s.UserID) })
		return code, msg, s
	}
	if code, msg, _ := registerWith(email); code != http.StatusCreated {
		t.Fatalf("register: %d %s", code, msg)
	}
	for _, same := range []string{email, " " + email + " ", strings.ToUpper(email)} {
		if code, msg, _ := registerWith(same); code != http.StatusBadRequest || !strings.Contains(msg, "email is already in use") {
			t.Errorf("taken email %q: %d %q", same, code, msg)
		}
	}
}

func TestLogin(t *testing.T) {
	first := register(t)
	code, msg, second := login(t, first.Username, testPassword)
	if code != http.StatusOK || second.UserID != first.UserID {
		t.Fatalf("login: %d %s, user %s", code, msg, second.UserID)
	}
	if err := accessError(second.Token); err != nil {
		t.Errorf("new access token rejected: %v", err)
	}

	// Only one session is allowed: signing in ends the previous one completely.
	if accessError(first.Token) == nil {
		t.Error("the access token of the previous session still works")
	}
	if code, _, _ := refresh(t, first.RefreshToken); code != http.StatusUnauthorized {
		t.Errorf("the refresh token of the previous session: %d, want 401", code)
	}
	if code, msg, _ := refresh(t, second.RefreshToken); code != http.StatusOK {
		t.Errorf("new refresh token rejected: %d %s", code, msg)
	}
}

func TestLoginRejectsWrongCredentials(t *testing.T) {
	s := register(t)
	wrongCode, wrongMsg, _ := login(t, s.Username, "wrong-password")
	unknownCode, unknownMsg, _ := login(t, newUsername(), testPassword)
	if wrongCode != http.StatusUnauthorized {
		t.Errorf("wrong password: %d, want 401", wrongCode)
	}
	if wrongCode != unknownCode || wrongMsg != unknownMsg {
		t.Errorf("the reply reveals whether the user exists: %d %q and %d %q", wrongCode, wrongMsg, unknownCode, unknownMsg)
	}
	if code, _, _ := post(t, testHandlers.Login, `{`); code != http.StatusBadRequest {
		t.Errorf("not JSON: %d, want 400", code)
	}
	if err := accessError(s.Token); err != nil {
		t.Errorf("a failed login must not end the current session: %v", err)
	}
}

func TestRefreshRotatesToken(t *testing.T) {
	s := register(t)
	code, msg, next := refresh(t, s.RefreshToken)
	if code != http.StatusOK || next.UserID != s.UserID || next.Username != s.Username {
		t.Fatalf("refresh: %d %s %+v", code, msg, next)
	}
	if next.RefreshToken == s.RefreshToken {
		t.Error("the refresh token was not replaced")
	}
	for _, token := range []string{next.Token, s.Token} { // it is still the same session
		if err := accessError(token); err != nil {
			t.Errorf("access token rejected: %v", err)
		}
	}
	if code, msg, _ := refresh(t, next.RefreshToken); code != http.StatusOK {
		t.Errorf("next token: %d %s", code, msg)
	}
}

// expiry returns when a stored refresh token expires.
func expiry(t *testing.T, raw string) (at time.Time) {
	t.Helper()
	if err := testAccounts.conn.QueryRow(`SELECT expires_at FROM refresh_tokens WHERE token_hash = $1`, hashToken(raw)).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestLostRefreshCanBeRepeated(t *testing.T) {
	s := register(t)
	refresh(t, s.RefreshToken) // the response does not reach the client
	replacedUntil := expiry(t, s.RefreshToken)
	if left := time.Until(replacedUntil); left <= 0 || left > replacedTokenTTL {
		t.Errorf("the replaced token is valid for %v, want at most %v", left, replacedTokenTTL)
	}
	code, msg, next := refresh(t, s.RefreshToken)
	if code != http.StatusOK || accessError(next.Token) != nil {
		t.Fatalf("repeated refresh: %d %s", code, msg)
	}
	if got := expiry(t, s.RefreshToken); !got.Equal(replacedUntil) {
		t.Errorf("the second use moved the expiry from %v to %v", replacedUntil, got)
	}
	if left := time.Until(expiry(t, next.RefreshToken)); left <= replacedTokenTTL {
		t.Errorf("the new token is valid for %v only", left)
	}

	if _, err := testAccounts.conn.Exec(`UPDATE refresh_tokens SET expires_at = $2 WHERE token_hash = $1`,
		hashToken(s.RefreshToken), time.Now().UTC().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := refresh(t, s.RefreshToken); code != http.StatusUnauthorized {
		t.Errorf("replaced token after its time: %d, want 401", code)
	}
	// It must not end the session either.
	post(t, testHandlers.Logout, toJSON(map[string]string{"refresh_token": s.RefreshToken}))
	if err := accessError(next.Token); err != nil {
		t.Errorf("an expired token ended the session: %v", err)
	}
}

func TestReplacedTokenEndsWithSession(t *testing.T) {
	for name, end := range map[string]func(s, next session){
		"logout": func(_, next session) {
			post(t, testHandlers.Logout, toJSON(map[string]string{"refresh_token": next.RefreshToken}))
		},
		"logout with the replaced token": func(s, _ session) {
			post(t, testHandlers.Logout, toJSON(map[string]string{"refresh_token": s.RefreshToken}))
		},
		"login": func(s, _ session) { login(t, s.Username, testPassword) },
	} {
		s := register(t)
		_, _, next := refresh(t, s.RefreshToken)
		end(s, next)
		for _, raw := range []string{s.RefreshToken, next.RefreshToken} {
			if code, _, _ := refresh(t, raw); code != http.StatusUnauthorized {
				t.Errorf("refresh after %s: %d, want 401", name, code)
			}
		}
		if accessError(next.Token) == nil {
			t.Errorf("the access token works after %s", name)
		}
	}
}

func TestRefreshTokenIsStoredHashed(t *testing.T) {
	s := register(t)
	var stored string
	if err := testAccounts.conn.QueryRow(`SELECT token_hash FROM refresh_tokens WHERE user_id = $1`, s.UserID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256([]byte(s.RefreshToken)); stored != hex.EncodeToString(sum[:]) {
		t.Errorf("stored value = %q, want the SHA-256 of the token", stored)
	}
}

func TestRefreshRejectsInvalidToken(t *testing.T) {
	s := register(t)
	if code, _, _ := refresh(t, "unknown"); code != http.StatusUnauthorized {
		t.Errorf("unknown token: %d, want 401", code)
	}
	for _, body := range []string{`{`, `{}`} {
		if code, _, _ := post(t, testHandlers.Refresh, body); code != http.StatusBadRequest {
			t.Errorf("body %s: %d, want 400", body, code)
		}
	}
	if _, err := testAccounts.conn.Exec(`UPDATE refresh_tokens SET expires_at = $2 WHERE user_id = $1`,
		s.UserID, time.Now().UTC().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := refresh(t, s.RefreshToken); code != http.StatusUnauthorized {
		t.Errorf("expired token: %d, want 401", code)
	}
}

func TestConcurrentRefresh(t *testing.T) {
	s := register(t)
	const clients = 8
	codes := make([]int, clients)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			body := toJSON(map[string]string{"refresh_token": s.RefreshToken})
			testHandlers.Refresh(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
			codes[i] = rec.Code
		}()
	}
	wg.Wait()
	for _, code := range codes {
		if code != http.StatusOK {
			t.Errorf("code %d, want 200", code)
		}
	}
}

func TestAuthHandlersAcceptOnlyPost(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{"register": testHandlers.Register, "login": testHandlers.Login, "refresh": testHandlers.Refresh} {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d, want 405", name, rec.Code)
		}
	}
}
