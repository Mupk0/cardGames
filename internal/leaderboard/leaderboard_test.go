package leaderboard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
)

type fakeRepo struct {
	kind    string
	leaders []db.Leader
	err     error
}

func (f fakeRepo) Leaderboard(_ context.Context, kind, playerID string, limit int) ([]db.Leader, error) {
	if kind != f.kind || playerID != "me" || limit != size {
		return nil, errors.New("wrong arguments")
	}
	return f.leaders, f.err
}

func TestHandler(t *testing.T) {
	failure := errors.New("details for the log")
	signedIn := func(*http.Request) (string, error) { return "me", nil }
	signedOut := func(*http.Request) (string, error) { return "", failure }
	leaders := []db.Leader{
		{PlayerID: "bob-id", Place: 1, Username: "bob", Rating: 1600, Wins: 5, Losses: 1},
		{PlayerID: "me", Place: 42, Username: "alice", Rating: 1476, Losses: 1},
	}
	for name, c := range map[string]struct {
		repo   fakeRepo
		method string
		auth   func(*http.Request) (string, error)
		query  string
		status int
		body   string
	}{
		"players": {fakeRepo{kind: games.Durak, leaders: leaders}, http.MethodGet, signedIn, "", http.StatusOK, `{"status":"ok","data":{"players":[` +
			`{"place":1,"username":"bob","rating":1600,"wins":5,"losses":1},` +
			`{"place":42,"username":"alice","rating":1476,"wins":0,"losses":1,"me":true}]}}`},
		"nobody":  {fakeRepo{kind: games.TwentyOne}, http.MethodGet, signedIn, "?kind=twenty_one", http.StatusOK, `{"status":"ok","data":{"players":[]}}`},
		"method":  {fakeRepo{}, http.MethodPost, signedIn, "", http.StatusMethodNotAllowed, `"method_not_allowed"`},
		"session": {fakeRepo{}, http.MethodGet, signedOut, "", http.StatusUnauthorized, `"session_expired"`},
		"storage": {fakeRepo{kind: games.Durak, err: failure}, http.MethodGet, signedIn, "", http.StatusInternalServerError, `"server_error"`},
		"kind":    {fakeRepo{}, http.MethodGet, signedIn, "?kind=chess", http.StatusBadRequest, `"invalid_request"`},
	} {
		w := httptest.NewRecorder()
		Handler(c.repo, games.All(), c.auth)(w, httptest.NewRequest(c.method, "/api/leaderboard"+c.query, nil))
		if body := w.Body.String(); w.Code != c.status || !strings.Contains(body, c.body) || strings.Contains(body, failure.Error()) || strings.Contains(body, "bob-id") {
			t.Errorf("%s: %d %s", name, w.Code, body)
		}
	}
}
