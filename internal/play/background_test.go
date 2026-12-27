//go:build !integration

package play

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/games"
	"github.com/Mupk0/cardsGo/internal/tasks"
	"github.com/Mupk0/cardsGo/internal/telemetry"
	"github.com/google/uuid"
)

// failingRepo fails the chosen operations as an unavailable database does.
type failingRepo struct {
	GameRepository
	load, save, finish, active, filter bool
	expired                            *atomic.Bool // changed while the checker is running
}

var errDatabase = errors.New("database is down")

func (r *failingRepo) LoadGame(ctx context.Context, id string) (*db.GameModel, error) {
	if r.load {
		return nil, errDatabase
	}
	return r.GameRepository.LoadGame(ctx, id)
}

func (r *failingRepo) SaveGame(ctx context.Context, g *db.GameModel, event db.GameEvent) error {
	if r.save {
		return errDatabase
	}
	return r.GameRepository.SaveGame(ctx, g, event)
}

func (r *failingRepo) FinishGame(ctx context.Context, g *db.GameModel, event db.GameEvent, loserID string) error {
	if r.finish {
		return errDatabase
	}
	return r.GameRepository.FinishGame(ctx, g, event, loserID)
}

func (r *failingRepo) GetActiveGameForPlayer(ctx context.Context, id string) (string, error) {
	if r.active {
		return "", errDatabase
	}
	return r.GameRepository.GetActiveGameForPlayer(ctx, id)
}

func (r *failingRepo) GetExpiredGames(ctx context.Context, before time.Time) ([]string, error) {
	if r.expired != nil && r.expired.Load() {
		return nil, errDatabase
	}
	return r.GameRepository.GetExpiredGames(ctx, before)
}

func (r *failingRepo) FilterFinishedGames(ctx context.Context, ids []string) ([]string, error) {
	if r.filter {
		return nil, errDatabase
	}
	return r.GameRepository.FilterFinishedGames(ctx, ids)
}

func newService(ctx context.Context, r *failingRepo) *Service {
	r.GameRepository = repo
	return New(Config{Repo: r, Engines: games.All(), Players: repo, Connections: conns, Tasks: tasks.NewGroup(ctx), TurnTimeout: 30 * time.Second})
}

// panickingRepo has a bug in one operation until it is fixed.
type panickingRepo struct {
	GameRepository
	load, expired atomic.Bool
}

func (r *panickingRepo) LoadGame(ctx context.Context, id string) (*db.GameModel, error) {
	if r.load.Load() {
		panic("bug in LoadGame")
	}
	return r.GameRepository.LoadGame(ctx, id)
}

func (r *panickingRepo) GetExpiredGames(ctx context.Context, before time.Time) ([]string, error) {
	if r.expired.Load() {
		panic("bug in GetExpiredGames")
	}
	return r.GameRepository.GetExpiredGames(ctx, before)
}

func TestPanicDoesNotStopTheGame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		r := &panickingRepo{GameRepository: repo}
		s := New(Config{Repo: r, Engines: games.All(), Players: repo, Connections: conns, Tasks: tasks.NewGroup(ctx), TurnTimeout: 30 * time.Second})
		tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})

		r.load.Store(true)
		func() {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			playCard(ctx, s, tb.attacker, "6S", "")
		}()
		r.load.Store(false)
		if unlock, ok := s.tryLockGame(tb.id); !ok {
			t.Fatal("the game stays locked after a panic")
		} else {
			unlock()
		}

		r.expired.Store(true)
		s.StartTurnTimeoutChecker()
		time.Sleep(31 * time.Second)
		synctest.Wait()
		r.expired.Store(false)
		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		if tb.load().CurrentPlayerID != tb.defender {
			t.Error("the timeout checker has not survived a panic")
		}
		stop()
		synctest.Wait()
	})
}

func TestBackgroundWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		r := &failingRepo{expired: new(atomic.Bool)}
		s := newService(ctx, r)
		tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
		s.StartTurnTimeoutChecker()
		s.StartTurnTimeoutChecker() // the second call does nothing
		s.StartCleanup()

		time.Sleep(29 * time.Second)
		synctest.Wait()
		if tb.load().CurrentPlayerID != tb.attacker {
			t.Error("the turn was ended before the limit")
		}
		r.expired.Store(true) // the checker must survive an unavailable database
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if tb.load().CurrentPlayerID != tb.attacker {
			t.Error("the turn was ended without the database")
		}
		r.expired.Store(false)
		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		if tb.load().CurrentPlayerID != tb.defender {
			t.Error("the expired turn was not ended")
		}

		finishedID := "it-" + uuid.NewString()
		s.inMemory(finishedID)
		if err := repo.CreateGame(ctx, &db.GameModel{ID: finishedID, Finished: true}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if s.snapshotGameStates()[finishedID] != nil {
			t.Error("the finished game was not removed from memory")
		}

		stop()
		synctest.Wait() // a leaked worker would fail the test
	})
}

// saveErrors returns the value of the metric that an alert is based on.
func saveErrors(t *testing.T, operation string) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	telemetry.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	_, rest, ok := strings.Cut(rec.Body.String(), `cardsgo_save_errors_total{operation="`+operation+`"} `)
	value, _, _ := strings.Cut(rest, "\n")
	n, err := strconv.ParseFloat(value, 64)
	if !ok || err != nil {
		t.Fatalf("no save errors of %s in the metrics: %v", operation, err)
	}
	return n
}

func TestFinishedGameIsNotASaveError(t *testing.T) {
	before := saveErrors(t, telemetry.SaveMove)
	countSaveError(telemetry.SaveMove, nil)
	countSaveError(telemetry.SaveMove, fmt.Errorf("save game: %w", db.ErrGameFinished))
	if n := saveErrors(t, telemetry.SaveMove); n != before {
		t.Errorf("save errors = %v, want %v", n, before)
	}
}

func TestDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	attack := setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}}
	defend := setup{
		attacker: []string{"9D"}, defender: []string{"7S", "8D"}, phase: "defend", table: map[string]string{"6S": ""},
	}
	lastCard := defend
	lastCard.attacker = nil

	tests := []struct {
		name    string
		repo    failingRepo
		setup   setup
		act     func(*Service, *table)
		wantErr string // sent to the defender; "" means nothing is sent
	}{
		{"search for the game", failingRepo{active: true}, defend, func(s *Service, tb *table) { pickUp(ctx, s, tb.defender) }, "You are not in any active game"},
		{"load", failingRepo{load: true}, defend, func(s *Service, tb *table) { pickUp(ctx, s, tb.defender) }, "You are not in any active game"},
		{"save a move", failingRepo{save: true}, defend, func(s *Service, tb *table) { pickUp(ctx, s, tb.defender) }, "Error saving game state"},
		{"finish by a move", failingRepo{finish: true}, lastCard, func(s *Service, tb *table) { pickUp(ctx, s, tb.defender) }, "Error saving game state"},
		{"give up", failingRepo{finish: true}, attack, func(s *Service, tb *table) { s.GiveUp(ctx, tb.defender) }, "Error processing give up"},
		{"active game request", failingRepo{active: true}, attack, func(s *Service, tb *table) { s.SendActiveGame(ctx, tb.defender) }, "Something went wrong; please try again"},
		{"state request", failingRepo{load: true}, attack, func(s *Service, tb *table) { s.RequestState(ctx, tb.defender, tb.id) }, "Game not found"},
		{"send the state", failingRepo{load: true}, attack, func(s *Service, tb *table) { s.SendState(ctx, tb.defender, tb.id) }, ""},
		{"resume", failingRepo{load: true}, attack, func(s *Service, tb *table) {
			if s.Resume(ctx, tb.defender) {
				t.Error("resume reported success")
			}
		}, ""},
		{"announce", failingRepo{load: true}, attack, func(s *Service, tb *table) { s.AnnounceNewGame(ctx, tb.id) }, ""},
		{"timeout: load", failingRepo{load: true}, defend, func(s *Service, tb *table) { s.checkGameTimeout(ctx, tb.id) }, ""},
		{"timeout: save", failingRepo{save: true}, defend, func(s *Service, tb *table) {
			g := loadForPlay(t, tb.id)
			g.TurnStartTime = time.Now().Add(-time.Hour)
			s.handleTurnTimeout(ctx, tb.id, g)
			if n := s.inMemory(tb.id).missedTurnCount(tb.defender); n != 0 {
				t.Errorf("missed turns = %d: a turn that was not ended is not missed", n)
			}
		}, ""},
		{"timeout: finish", failingRepo{finish: true}, lastCard, func(s *Service, tb *table) {
			s.handleTurnTimeout(ctx, tb.id, loadForPlay(t, tb.id))
		}, ""},
		{"metrics and cleanup", failingRepo{filter: true}, attack, func(s *Service, tb *table) {
			s.inMemory(tb.id)
			s.cleanupFinishedGames()
			if m := s.Metrics(); m.ActiveGamesCount != 1 || m.FinishedGamesCount != 0 {
				t.Errorf("metrics = %+v", m)
			}
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newService(ctx, &tt.repo)
			tb := newTable(t, tt.setup)
			before := tb.load()
			moveErrors, finishErrors := saveErrors(t, telemetry.SaveMove), saveErrors(t, telemetry.SaveFinish)
			tt.act(s, tb)
			if got := saveErrors(t, telemetry.SaveMove) > moveErrors; got != tt.repo.save {
				t.Errorf("a failed move is counted: %v, want %v", got, tt.repo.save)
			}
			if got := saveErrors(t, telemetry.SaveFinish) > finishErrors; got != tt.repo.finish {
				t.Errorf("a failed end of the game is counted: %v, want %v", got, tt.repo.finish)
			}
			if tt.wantErr != "" {
				if got := readError(t, tb.defenderConn); got != tt.wantErr {
					t.Errorf("error = %q, want %q", got, tt.wantErr)
				}
			}
			if len(tb.defenderConn.messages) != 0 {
				t.Errorf("unexpected message: %s", tb.defenderConn.next(t))
			}
			if after := tb.load(); !reflect.DeepEqual(after, before) {
				t.Errorf("the game has changed:\n got %+v\nwant %+v", after, before)
			}
		})
	}
}
