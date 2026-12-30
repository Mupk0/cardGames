package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
)

type fakeRepo struct {
	entries []db.HistoryEntry
	err     error
	asked   string
}

func (f *fakeRepo) GameHistory(_ context.Context, playerID, kind, before string, limit int) ([]db.HistoryEntry, error) {
	f.asked = playerID + "/" + kind + "/" + before
	return f.entries[:min(limit, len(f.entries))], f.err
}

func signedIn(*http.Request) (string, error) { return "me", nil }

func request(t *testing.T, repo *fakeRepo, method, query string, auth func(*http.Request) (string, error)) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	Handler(repo, games.All(), auth)(w, httptest.NewRequest(method, "/api/games"+query, nil))
	return w.Code, w.Body.String()
}

func TestGamesAreDescribedForThePlayer(t *testing.T) {
	end := time.Date(2026, 12, 25, 15, 0, 0, 0, time.FixedZone("", 3*3600))
	n := func(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }
	repo := &fakeRepo{entries: []db.HistoryEntry{
		{GameID: "g4", Kind: "durak", FinishedAt: end, LoserID: "bob-id", FinishReason: "give_up", Opponent: "Bob", RatingBefore: n(1500), RatingAfter: n(1524)},
		{GameID: "g3", Kind: "durak", FinishedAt: end, LoserID: "me", FinishReason: "cards", Opponent: "Bob"},
		{GameID: "g2", Kind: "other", FinishedAt: end},
	}}
	code, body := request(t, repo, http.MethodGet, "?before=g5", signedIn)
	want := `{"status":"ok","data":{"games":[` +
		`{"game_id":"g4","kind":"durak","finished_at":"2026-12-25T12:00:00Z","outcome":"won","finish_reason":"give_up","opponent":"Bob","rating_before":1500,"rating_after":1524},` +
		`{"game_id":"g3","kind":"durak","finished_at":"2026-12-25T12:00:00Z","outcome":"lost","finish_reason":"cards","opponent":"Bob"},` +
		`{"game_id":"g2","kind":"other","finished_at":"2026-12-25T12:00:00Z","outcome":"draw"}],"has_more":false}}`
	if code != http.StatusOK || strings.TrimSpace(body) != want {
		t.Errorf("%d %s\nwant %s", code, body, want)
	}
	if repo.asked != "me//g5" {
		t.Errorf("asked for %s", repo.asked)
	}
	if code, _ := request(t, repo, http.MethodGet, "?kind=twenty_one&before=g5", signedIn); code != http.StatusOK || repo.asked != "me/twenty_one/g5" {
		t.Errorf("one kind: %d, asked for %s", code, repo.asked)
	}
}

func TestPages(t *testing.T) {
	for count, want := range map[int]struct {
		games int
		more  bool
	}{0: {0, false}, pageSize: {pageSize, false}, pageSize + 1: {pageSize, true}} {
		repo := &fakeRepo{}
		for i := range count {
			repo.entries = append(repo.entries, db.HistoryEntry{GameID: fmt.Sprint("g", i)})
		}
		_, body := request(t, repo, http.MethodGet, "", signedIn)
		var got Response
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatal(err)
		}
		if got.Data.Games == nil || len(got.Data.Games) != want.games || got.Data.HasMore != want.more {
			t.Errorf("%d games: %s", count, body)
		}
	}
}

func TestErrors(t *testing.T) {
	failure := errors.New("details for the log")
	for name, c := range map[string]struct {
		repo          fakeRepo
		method, query string
		auth          func(*http.Request) (string, error)
		status        int
		code          string
	}{
		"method":  {fakeRepo{}, http.MethodPost, "", signedIn, http.StatusMethodNotAllowed, "method_not_allowed"},
		"session": {fakeRepo{}, http.MethodGet, "", func(*http.Request) (string, error) { return "", failure }, http.StatusUnauthorized, "session_expired"},
		"guest": {fakeRepo{}, http.MethodGet, "", func(*http.Request) (string, error) {
			return "", apperr.New(apperr.AccountRequired, "")
		}, http.StatusForbidden, "account_required"},
		"before":  {fakeRepo{}, http.MethodGet, "?before=a%20b", signedIn, http.StatusBadRequest, "invalid_request"},
		"kind":    {fakeRepo{}, http.MethodGet, "?kind=chess", signedIn, http.StatusBadRequest, "invalid_request"},
		"storage": {fakeRepo{err: failure}, http.MethodGet, "", signedIn, http.StatusInternalServerError, "server_error"},
	} {
		status, body := request(t, &c.repo, c.method, c.query, c.auth)
		if status != c.status || !strings.Contains(body, `"`+c.code+`"`) || strings.Contains(body, failure.Error()) {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
}
