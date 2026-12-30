package ws

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/store/storetest"
)

// brokenSessions cannot check sessions while the database does not answer.
type brokenSessions struct {
	*storetest.Memory
	broken atomic.Bool
	failed atomic.Int32
}

func (r *brokenSessions) ValidateAccessSession(ctx context.Context, userID string, sessionID int64) error {
	if r.broken.Load() {
		r.failed.Add(1)
		return errors.New("database is unavailable")
	}
	return r.Memory.ValidateAccessSession(ctx, userID, sessionID)
}

// The client signs out when it is told that the session has ended, so that must not be said because of the database.
func TestDatabaseFailureDoesNotEndSessions(t *testing.T) {
	repo := &brokenSessions{Memory: storetest.NewMemory()}
	_, url := startServer(t, pingConfig(500*time.Millisecond), repo)
	c := dial(t, url, repo.AddUser(1500))
	waitLobby(t, c, 1, 0)

	repo.broken.Store(true)
	send(t, c, `{"type":"set_ready","ready":true}`)
	readUntil(t, c, "an error", func(m lobbyMessage) bool {
		if m.Searching != 0 {
			t.Error("the message was executed without checking the session")
		}
		return m.Type == "error"
	})
	answer, pings := c.PingHandler(), 0
	c.SetPingHandler(func(data string) error {
		if pings++; pings == 2 {
			if repo.failed.Load() < 3 {
				t.Error("the session was not checked before the pings")
			}
			repo.broken.Store(false)
			send(t, c, `{"type":"set_ready","ready":true}`)
		}
		return answer(data)
	})
	readUntil(t, c, "the search", func(m lobbyMessage) bool { return m.Searching == 1 })
}

func TestDatabaseFailureIsNotUnauthorized(t *testing.T) {
	repo := &brokenSessions{Memory: storetest.NewMemory()}
	srv, url := startServer(t, testConfig, repo)
	id := repo.AddUser(1500)
	token, err := testJWT.GenerateToken(id, "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	ticket := func() int {
		r := httptest.NewRequest(http.MethodPost, "/api/ws-ticket", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		srv.IssueTicket(rec, r)
		return rec.Code
	}
	repo.broken.Store(true)
	if code := ticket(); code != http.StatusServiceUnavailable {
		t.Errorf("ticket: %d", code)
	}
	if _, code := dialToken(t, url, token); code != http.StatusServiceUnavailable {
		t.Errorf("connection: %d", code)
	}
	repo.broken.Store(false)
	repo.ReplaceSession(id)
	if code := ticket(); code != http.StatusUnauthorized {
		t.Errorf("ticket of an ended session: %d", code)
	}
}
