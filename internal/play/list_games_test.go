package play

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
)

type countingRepo struct {
	GameRepository
	calls int
	err   error
}

func (r *countingRepo) ListRatedGames(ctx context.Context, _ int) (db.RatedGames, error) {
	r.calls++
	if ctx.Err() != nil {
		return db.RatedGames{}, ctx.Err()
	}
	return db.RatedGames{Games: []db.ActiveGame{{ID: "1"}}}, r.err
}

func TestListOfGamesIsShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &countingRepo{}
		s := &Service{repo: repo}
		gone, cancel := context.WithCancel(t.Context())
		cancel() // others get the same answer, so it must not depend on who has asked
		for _, ctx := range []context.Context{gone, t.Context(), t.Context()} {
			if games, err := s.ratedGames(ctx); err != nil || len(games.Games) != 1 {
				t.Errorf("games = %v, %v", games, err)
			}
		}
		if repo.calls != 1 {
			t.Errorf("%d queries, want 1", repo.calls)
		}
		repo.err = errors.New("database is unavailable")
		time.Sleep(listedGamesAge)
		if _, err := s.ratedGames(t.Context()); err == nil || repo.calls != 2 {
			t.Errorf("the list is not renewed: %v, %d queries", err, repo.calls)
		}
	})
}
