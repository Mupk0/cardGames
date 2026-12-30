//go:build integration

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/util"
	"github.com/google/uuid"
)

func newGuest(t *testing.T) (user *User, refresh string) {
	t.Helper()
	user, _, refresh, err := testAccounts.CreateGuest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testAccounts.conn.Exec(`DELETE FROM users WHERE id = $1`, user.ID)
		_, _ = testAccounts.conn.Exec(`DELETE FROM players WHERE id = $1`, user.ID)
	})
	return user, refresh
}

// playGame saves a game of these players.
func playGame(t *testing.T, finished bool, players ...string) string {
	t.Helper()
	g := &db.GameModel{
		ID: "it-" + uuid.NewString(), Kind: "durak", PlayerIDs: players, Position: json.RawMessage(`{}`),
		CurrentPlayerID: players[0], StartTime: time.Now(), TurnStartTime: time.Now(), Unrated: true,
	}
	if err := testAccounts.db.CreateGame(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = testAccounts.conn.Exec(`DELETE FROM games WHERE id = $1`, g.ID) })
	if finished {
		endGame(t, g.ID)
	}
	return g.ID
}

func endGame(t *testing.T, id string) {
	t.Helper()
	if _, err := testAccounts.conn.Exec(`UPDATE games SET finished = true, finished_at = now(), current_player = '' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func exists(t *testing.T, table, id string) (found bool) {
	t.Helper()
	if err := testAccounts.conn.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = $1)`, id).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

func postJSON(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestGuestSession(t *testing.T) {
	w := postJSON(testHandlers.Guest, `{"use_cookie":true}`)
	var resp struct {
		Data struct {
			session
			Guest bool `json:"guest"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || w.Code != http.StatusCreated {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	guest := resp.Data
	t.Cleanup(func() { _, _ = testAccounts.conn.Exec(`DELETE FROM users WHERE id = $1`, guest.UserID) })
	if !guest.Guest || !util.IsGuestName(guest.Username) || guest.RefreshToken != "" || len(w.Result().Cookies()) != 1 {
		t.Errorf("%s, cookies %v", w.Body, w.Result().Cookies())
	}
	if err := accessError(guest.Token); err != nil {
		t.Errorf("access token rejected: %v", err)
	}
	code, msg, again := refresh(t, w.Result().Cookies()[0].Value)
	if code != http.StatusOK || again.UserID != guest.UserID {
		t.Errorf("refresh: %d %s", code, msg)
	}
	for _, password := range []string{"", testPassword} {
		if code, _, _ := login(t, guest.Username, password); code != http.StatusUnauthorized {
			t.Errorf("login of a guest with %q: %d", password, code)
		}
	}

	// A form on another site cannot declare JSON
	w = httptest.NewRecorder()
	testHandlers.Guest(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`)))
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("without a content type: %d", w.Code)
	}
}

func TestNamesOfGuestsAreReserved(t *testing.T) {
	for _, name := range []string{"guest-48213", "Guest-1"} {
		if _, err := testAccounts.CreateUser(t.Context(), name, newEmail(), testPassword); apperr.From(err).Code != apperr.UsernameTaken {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestGuestRegisters(t *testing.T) {
	ctx := t.Context()
	taken := register(t)
	guest, refreshToken := newGuest(t)
	sid, err := testAccounts.GetAuthSessionID(ctx, guest.ID)
	if err != nil {
		t.Fatal(err)
	}
	oldToken, err := testJWT.GenerateToken(guest.ID, guest.Username, sid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testAccounts.GetUserByIDCached(ctx, guest.ID); err != nil { // the cache must not keep the guest
		t.Fatal(err)
	}
	h := testHandlers.RegisterGuest(func(*http.Request) (string, error) { return guest.ID, nil })
	name, email := newUsername(), newEmail()
	form := func(name, email, password string) string {
		return toJSON(map[string]string{"username": name, "email": email, "password": password})
	}
	for code, body := range map[string]string{
		apperr.UsernameTaken:    form(taken.Username, email, testPassword),
		apperr.EmailInvalid:     form(name, "nothing", testPassword),
		apperr.PasswordTooShort: form(name, email, "short"),
		apperr.InvalidRequest:   "{",
	} {
		if w := postJSON(h, body); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"`+code+`"`) {
			t.Errorf("want %s: %d %s", code, w.Code, w.Body)
		}
	}

	code, msg, s := post(t, h, form(name, strings.ToUpper(email), testPassword))
	if code != http.StatusOK || s.UserID != guest.ID || s.Username != name || s.RefreshToken != "" {
		t.Fatalf("%d %s %+v", code, msg, s)
	}
	user, err := testAccounts.GetUserByIDCached(ctx, guest.ID)
	if err != nil || user.Guest || user.Username != name || *user.Email != email {
		t.Errorf("user = %+v, %v", user, err)
	}
	// The session goes on: the open connection has the old token
	for _, token := range []string{oldToken, s.Token} {
		if err := accessError(token); err != nil {
			t.Errorf("access token rejected: %v", err)
		}
	}
	if code, msg, _ := refresh(t, refreshToken); code != http.StatusOK {
		t.Errorf("refresh: %d %s", code, msg)
	}
	if w := postJSON(h, form(newUsername(), newEmail(), testPassword)); !strings.Contains(w.Body.String(), apperr.AlreadyRegistered) {
		t.Errorf("the second time: %d %s", w.Code, w.Body)
	}
	if code, msg, _ := login(t, name, testPassword); code != http.StatusOK {
		t.Errorf("login: %d %s", code, msg)
	}

	unknown := testHandlers.RegisterGuest(func(*http.Request) (string, error) { return "", errors.New("no session") })
	if w := postJSON(unknown, "{}"); w.Code != http.StatusUnauthorized {
		t.Errorf("without a session: %d", w.Code)
	}
}

func TestLostGuestsAreDeleted(t *testing.T) {
	ctx := t.Context()
	leave := func(refresh string) {
		t.Helper()
		if _, err := testAccounts.EndSession(ctx, refresh); err != nil {
			t.Fatal(err)
		}
	}
	clean := func() {
		t.Helper()
		if _, err := testAccounts.DeleteLostGuests(ctx); err != nil {
			t.Fatal(err)
		}
	}
	registered := register(t)
	_, _ = testAccounts.conn.Exec(`DELETE FROM refresh_tokens WHERE user_id = $1`, registered.UserID)
	here, _ := newGuest(t)
	lost, lostToken := newGuest(t)
	friend, friendToken := newGuest(t)
	playing, playingToken := newGuest(t)

	withBot := playGame(t, true, lost.ID, db.BotID)
	withLost := playGame(t, true, lost.ID, friend.ID)
	withRegistered := playGame(t, true, friend.ID, registered.UserID)
	unfinished := playGame(t, false, playing.ID, db.BotID)
	leave(lostToken)
	leave(playingToken)
	clean()

	want := func(what, table, id string, found bool) {
		t.Helper()
		if exists(t, table, id) != found {
			t.Errorf("%s: exists = %v", what, !found)
		}
	}
	want("a registered player without a session", "users", registered.UserID, true)
	want("a guest with a session", "users", here.ID, true)
	want("a lost guest", "users", lost.ID, false)
	want("a guest in a game", "users", playing.ID, true)
	want("the game in progress", "games", unfinished, true)
	want("a game with the bot", "games", withBot, false)
	want("a game with a guest who may still register", "games", withLost, true)

	endGame(t, unfinished)
	leave(friendToken)
	clean()
	want("the guest after the game", "users", playing.ID, false)
	want("the player after the game", "players", playing.ID, false)
	want("the finished game", "games", unfinished, false)
	want("a game of two lost guests", "games", withLost, false)
	want("a game with a registered player", "games", withRegistered, true)
	want("the bot", "players", db.BotID, true)
}

func TestCleanupIsStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := testAccounts.DeleteLostGuests(ctx); err == nil {
		t.Error("no error from a cancelled cleanup")
	}
}
