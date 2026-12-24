package lobby

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/store/storetest"
	"github.com/Mupk0/cardsGo/internal/tasks"
)

// recorder remembers what the service sends.
type recorder struct {
	mu         sync.Mutex
	errors     []string
	announced  []string
	broadcasts int
}

func (r *recorder) SendError(_ context.Context, _, message string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errors = append(r.errors, message)
}

func (r *recorder) Broadcast(context.Context, any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.broadcasts++
}

func (r *recorder) AnnounceNewGame(_ context.Context, gameID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.announced = append(r.announced, gameID)
}

func (r *recorder) games() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.announced)
}

func newService(t *testing.T, repo LobbyRepository, users Users) (*Service, *recorder) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	group := tasks.NewGroup(ctx)
	t.Cleanup(func() { stop(); <-group.Close() })
	r := &recorder{}
	return New(Config{Repo: repo, Users: users, Connections: r, Games: r, Tasks: group}), r
}

func TestReadyPlayersAreMatched(t *testing.T) {
	ctx := context.Background()
	repo := storetest.NewMemory()
	s, r := newService(t, repo, repo)
	a, b := repo.AddUser(1500), repo.AddUser(1510)
	s.Join(ctx, a)
	s.Join(ctx, b)
	s.SetReady(ctx, a, true)
	time.Sleep(300 * time.Millisecond)
	if got := r.games(); len(got) != 0 {
		t.Fatalf("started %v although one player is not ready", got)
	}
	s.SetReady(ctx, b, true)
	for deadline := time.Now().Add(3 * time.Second); len(r.games()) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no game started")
		}
	}

	g, err := repo.LoadGame(ctx, r.games()[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Players) != 2 || len(g.Players[0].Hand) != InitialCardsPerPlayer || len(g.Deck) != 42 {
		t.Errorf("game = %+v", g)
	}
	if left, _ := repo.LobbyList(ctx); len(left) != 0 {
		t.Errorf("players left in the lobby: %v", left)
	}
	s.SetReady(ctx, a, true)
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "already have an active game") {
		t.Errorf("errors = %v", r.errors)
	}
}

func TestMatchmakerWidensRatingWindow(t *testing.T) {
	ctx := context.Background()
	repo := storetest.NewMemory()
	s, r := newService(t, repo, repo)
	ids := []string{repo.AddUser(1500), repo.AddUser(1700)}
	for _, id := range ids {
		if err := repo.LobbyUpsert(ctx, id, true); err != nil {
			t.Fatal(err)
		}
	}
	s.startMatches(ctx)
	if got := r.games(); len(got) != 0 {
		t.Fatalf("started %v: the difference of 200 is allowed after 30 seconds only", got)
	}
	for _, id := range ids {
		repo.SetSearchStart(id, time.Now().Add(-31*time.Second))
	}
	s.startMatches(ctx)
	if got := r.games(); len(got) != 1 {
		t.Errorf("started %v, want one game", got)
	}
}

// failingRepo fails to read the lobby.
type failingRepo struct{ *storetest.Memory }

func (failingRepo) LobbyList(context.Context) ([]db.LobbyEntry, error) {
	return nil, errors.New("database is unavailable")
}

func TestLobbyIsNotSentWhenItCannotBeRead(t *testing.T) {
	repo := storetest.NewMemory()
	s, r := newService(t, failingRepo{repo}, repo)
	s.Broadcast(context.Background())
	if r.broadcasts != 0 {
		t.Error("players were told that the lobby is empty")
	}
}
