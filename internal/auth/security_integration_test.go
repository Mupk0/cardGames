//go:build integration

package auth

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/util"
	"golang.org/x/crypto/bcrypt"
)

// send calls the handler like a browser: with a content type and, if set, the refresh cookie.
func send(h http.HandlerFunc, contentType, body, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: refreshCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func refreshCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == refreshCookieName {
			return c
		}
	}
	t.Fatalf("no refresh cookie: %d %s", rec.Code, rec.Body)
	return nil
}

func captureLog(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	old := util.Logger
	util.Logger = slog.New(slog.NewTextHandler(&buf, nil))
	t.Cleanup(func() { util.Logger = old })
	return &buf
}

func TestRefreshCookie(t *testing.T) {
	const jsonType = "application/json"
	s := register(t)
	credentials := `{"username":"` + s.Username + `","password":"` + testPassword + `","use_cookie":true}`

	rec := send(testHandlers.Login, jsonType, credentials, "")
	first := refreshCookie(t, rec)
	if !first.HttpOnly || first.SameSite != http.SameSiteStrictMode || first.Path != "/api" || first.MaxAge <= 0 || first.Secure {
		t.Errorf("cookie attributes: %+v", first)
	}
	if strings.Contains(rec.Body.String(), "refresh_token") || strings.Contains(rec.Body.String(), first.Value) {
		t.Errorf("the refresh token is visible to scripts: %s", rec.Body)
	}

	secure := NewHandlers(testAccounts, testJWT, CookieOptions{Secure: true})
	rec = send(secure.Refresh, jsonType, `{}`, first.Value)
	second := refreshCookie(t, rec)
	var access struct{ Data session }
	if err := json.Unmarshal(rec.Body.Bytes(), &access); err != nil || accessError(access.Data.Token) != nil {
		t.Errorf("access token: %v, %s", err, rec.Body)
	}
	if rec.Code != http.StatusOK || second.Value == first.Value || !second.Secure {
		t.Errorf("refresh: %d, cookie %+v", rec.Code, second)
	}
	if rec := send(testHandlers.Refresh, jsonType, `{}`, first.Value); rec.Code != http.StatusOK {
		t.Errorf("repeated with the replaced cookie: %d", rec.Code)
	}

	// Requests that another site can send without CORS permission
	for _, h := range []http.HandlerFunc{testHandlers.Refresh, testHandlers.Logout} {
		if rec := send(h, "text/plain", `{}`, second.Value); rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("text/plain with the cookie: %d", rec.Code)
		}
	}
	if rec := send(testHandlers.Login, "text/plain", credentials, ""); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain login: %d", rec.Code)
	}

	rec = send(testHandlers.Logout, jsonType, `{}`, second.Value)
	if c := refreshCookie(t, rec); rec.Code != http.StatusOK || c.MaxAge >= 0 {
		t.Errorf("logout: %d, cookie %+v", rec.Code, c)
	}
	if accessError(access.Data.Token) == nil {
		t.Error("the access token works after the logout")
	}
	if n := countRefreshTokens(t, s.UserID); n != 0 {
		t.Errorf("%d refresh tokens left after logout", n)
	}
	if rec := send(testHandlers.Logout, jsonType, `{}`, ""); rec.Code != http.StatusOK {
		t.Errorf("logout without a session: %d", rec.Code)
	}
}

func TestMoveRefreshTokenToCookie(t *testing.T) {
	s := register(t)
	rec := send(testHandlers.Refresh, "application/json", `{"refresh_token":"`+s.RefreshToken+`","use_cookie":true}`, "")
	if c := refreshCookie(t, rec); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), c.Value) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestLoginAudit(t *testing.T) {
	s := register(t)
	log := captureLog(t)
	login(t, s.Username, "wrong-password")
	if got := log.String(); !strings.Contains(got, "Login failed") || !strings.Contains(got, "ip=192.0.2.1") {
		t.Errorf("failed login is not logged: %q", got)
	}
	_, _, session := login(t, s.Username, testPassword)
	got := log.String()
	if !strings.Contains(got, "event=login user_id="+s.UserID) {
		t.Errorf("token issue is not logged: %q", got)
	}
	for _, secret := range []string{"wrong-password", testPassword, session.Token, session.RefreshToken} {
		if strings.Contains(got, secret) {
			t.Errorf("the log contains a secret: %q", got)
		}
	}
}

func TestLoginTimeDoesNotRevealUsers(t *testing.T) {
	s := register(t)
	dummyHash()
	measure := func(username string) time.Duration {
		start := time.Now()
		if code, _, _ := login(t, username, "wrong-password"); code != http.StatusUnauthorized {
			t.Errorf("login as %q: %d", username, code)
		}
		return time.Since(start)
	}
	known, unknown := measure(s.Username), measure(newUsername())
	if unknown < known/3 {
		t.Errorf("unknown user is rejected in %v, known in %v", unknown, known)
	}
}

func TestLoginUpgradesPasswordHash(t *testing.T) {
	s := register(t)
	weak, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	setHash := func() {
		if _, err := testAccounts.conn.Exec(`UPDATE users SET password_hash = $1 WHERE id = $2`, string(weak), s.UserID); err != nil {
			t.Fatal(err)
		}
		testAccounts.InvalidateUserCache(s.UserID)
	}
	storedCost := func() int {
		user, err := testAccounts.GetUserByID(t.Context(), s.UserID)
		if err != nil {
			t.Fatal(err)
		}
		cost, _ := bcrypt.Cost([]byte(user.PasswordHash))
		return cost
	}
	setHash()
	if login(t, s.Username, "wrong-password"); storedCost() != bcrypt.MinCost {
		t.Error("a failed login changed the hash")
	}
	for range 2 { // the second login uses the new hash
		if code, msg, _ := login(t, s.Username, testPassword); code != http.StatusOK {
			t.Fatalf("login: %d %s", code, msg)
		}
		if got := storedCost(); got != bcryptCost {
			t.Errorf("cost = %d, want %d", got, bcryptCost)
		}
	}
}
