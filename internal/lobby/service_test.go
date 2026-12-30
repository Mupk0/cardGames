package lobby

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/store/storetest"
	"github.com/Mupk0/cardGames/internal/tasks"
)

// recorder remembers what the service sends.
type recorder struct {
	mu        sync.Mutex
	errors    []string
	codes     []string
	announced []string
	updates   []string       // e.g. "id 2/1": 2 players online, 1 searching
	invites   []string       // e.g. "id host=true", "id closed"
	code      string         // of the last invite sent
	kinds     []string       // of the invites sent
	searching map[string]int // in the last update
	delay     time.Duration  // of an announcement
	online    int
	gone      string // the player without a connection
}

func (r *recorder) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.online
}

func (r *recorder) IsConnected(playerID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gone != playerID
}

// drop does what happens when the connection of a player is lost. They may return right after it.
func (r *recorder) drop(s *Service, playerID string) {
	r.setGone(playerID)
	s.Drop(context.Background(), playerID)
	r.setGone("")
}

func (r *recorder) setGone(playerID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gone = playerID
}

func (r *recorder) setOnline(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.online = n
}

func (r *recorder) SendError(_ context.Context, _ string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errors = append(r.errors, err.Error())
	r.codes = append(r.codes, apperr.From(err).Code)
}

func (r *recorder) Send(_ context.Context, playerID string, msg any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch m := msg.(type) {
	case message.LobbyUpdate:
		r.updates = append(r.updates, fmt.Sprintf("%s %d/%d", playerID, m.Online, m.Searching))
		r.searching = m.SearchingByKind
	case message.Invite:
		r.invites = append(r.invites, fmt.Sprintf("%s host=%t", playerID, m.Host))
		r.code = m.Code
		r.kinds = append(r.kinds, m.Kind)
	case message.Rematch:
		r.invites = append(r.invites, playerID+" rematch "+m.Status)
	case message.BotOffer:
		r.invites = append(r.invites, playerID+" bot")
	case message.InviteClosed:
		r.invites = append(r.invites, playerID+" closed")
	}
}

// newUpdates returns the sorted updates sent since the last call.
func (r *recorder) newUpdates() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	updates := r.updates
	r.updates = nil
	slices.Sort(updates)
	return updates
}

func (r *recorder) AnnounceNewGame(_ context.Context, gameID string) {
	time.Sleep(r.delay)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.announced = append(r.announced, gameID)
}

func (r *recorder) games() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.announced)
}

func newService(t *testing.T, repo LobbyRepository) (*Service, *recorder) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	group := tasks.NewGroup(ctx)
	t.Cleanup(func() { stop(); <-group.Close() })
	r := &recorder{}
	return New(Config{Repo: repo, Engines: games.All(), Connections: r, Games: r, Tasks: group}), r
}

func TestReadyPlayersAreMatched(t *testing.T) {
	ctx := context.Background()
	repo := storetest.NewMemory()
	s, r := newService(t, repo)
	a, b := repo.AddUser(1500), repo.AddUser(1510)
	s.Join(ctx, a)
	s.Join(ctx, b)
	s.SetReady(ctx, a, true, "")
	time.Sleep(300 * time.Millisecond)
	if got := r.games(); len(got) != 0 {
		t.Fatalf("started %v although one player is not ready", got)
	}
	s.SetReady(ctx, b, true, "")
	for deadline := time.Now().Add(3 * time.Second); len(r.games()) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no game started")
		}
	}

	g, err := repo.LoadGame(ctx, r.games()[0])
	if err != nil {
		t.Fatal(err)
	}
	position, err := games.All().Decode(g.Kind, g.Position)
	if err != nil {
		t.Fatal(err)
	}
	if g.Kind != games.Durak || len(g.PlayerIDs) != 2 || g.CurrentPlayerID == "" || g.CurrentPlayerID != position.CurrentPlayer() {
		t.Errorf("game = %+v", g)
	}
	if left, _ := repo.LobbyList(ctx); len(left) != 0 {
		t.Errorf("players left in the lobby: %v", left)
	}
	s.SetReady(ctx, a, true, "")
	if len(r.errors) != 1 || !strings.Contains(r.errors[0], "already have an active game") {
		t.Errorf("errors = %v", r.errors)
	}
}

func TestMatchmakerWidensRatingWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		repo := storetest.NewMemory()
		s, r := newService(t, repo)
		ids := []string{repo.AddUser(1500), repo.AddUser(1700)}
		for _, id := range ids {
			if err := repo.LobbyUpsert(ctx, id, true, games.Durak); err != nil {
				t.Fatal(err)
			}
		}
		s.startMatches(ctx)
		synctest.Wait()
		if got := r.games(); len(got) != 0 {
			t.Fatalf("started %v: the difference of 200 is allowed after 30 seconds only", got)
		}
		for _, id := range ids {
			repo.SetSearchStart(id, time.Now().Add(-31*time.Second))
		}
		s.startMatches(ctx)
		synctest.Wait()
		if got := r.games(); len(got) != 1 {
			t.Errorf("started %v, want one game", got)
		}
	})
}

// failingRepo fails the chosen operations as an unavailable database does.
type failingRepo struct {
	*storetest.Memory
	list, upsert, remove, active, save, invites bool
}

var errDatabase = errors.New("database is unavailable")

func (r *failingRepo) LobbyList(ctx context.Context) ([]db.LobbyEntry, error) {
	if r.list {
		return nil, errDatabase
	}
	return r.Memory.LobbyList(ctx)
}

func (r *failingRepo) LobbyUpsert(ctx context.Context, id string, ready bool, kind string) error {
	if r.upsert {
		return errDatabase
	}
	return r.Memory.LobbyUpsert(ctx, id, ready, kind)
}

func (r *failingRepo) LobbyRemove(ctx context.Context, id string) error {
	if r.remove {
		return errDatabase
	}
	return r.Memory.LobbyRemove(ctx, id)
}

func (r *failingRepo) GetActiveGameForPlayer(ctx context.Context, id string) (string, error) {
	if r.active {
		return "", errDatabase
	}
	return r.Memory.GetActiveGameForPlayer(ctx, id)
}

func (r *failingRepo) SaveInvite(ctx context.Context, in db.Invite) error {
	if r.invites {
		return errDatabase
	}
	return r.Memory.SaveInvite(ctx, in)
}

func (r *failingRepo) CreateGame(ctx context.Context, g *db.GameModel) error {
	if r.save {
		return errDatabase
	}
	return r.Memory.CreateGame(ctx, g)
}

func TestLobbyIsNotSentWhenItCannotBeRead(t *testing.T) {
	repo := storetest.NewMemory()
	_ = repo.LobbyUpsert(t.Context(), repo.AddUser(1500), true, games.Durak)
	s, r := newService(t, &failingRepo{Memory: repo, list: true})
	s.sendUpdate(context.Background())
	if len(r.updates) != 0 {
		t.Error("players were told that the lobby is empty")
	}
}

func TestDatabaseErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		memory := storetest.NewMemory()
		repo := &failingRepo{Memory: memory}
		s, r := newService(t, repo)
		a, b := memory.AddUser(1500), memory.AddUser(1500)
		inLobby := func() int { l, _ := memory.LobbyList(ctx); return len(l) }

		repo.active = true
		s.SetReady(ctx, a, true, "")
		if len(r.errors) != 1 || !strings.Contains(r.errors[0], "Could not verify game state") || inLobby() != 0 {
			t.Errorf("errors = %v, in lobby: %d", r.errors, inLobby())
		}
		repo.active = false

		repo.upsert = true
		s.Join(ctx, a)
		s.SetReady(ctx, a, true, "")
		s.SetReady(ctx, a, false, "")
		repo.upsert = false
		if want := []string{apperr.SearchFailed, apperr.SearchFailed, apperr.ServerError}; !slices.Equal(r.codes, want) {
			t.Errorf("error codes = %v, want %v", r.codes, want)
		}

		for _, id := range []string{a, b} {
			if err := memory.LobbyUpsert(ctx, id, true, games.Durak); err != nil {
				t.Fatal(err)
			}
		}
		// Nobody may be lost from the lobby because a game could not be started.
		for name, broken := range map[string]*bool{"save": &repo.save, "active": &repo.active, "list": &repo.list} {
			*broken = true
			s.startMatches(ctx)
			synctest.Wait()
			*broken = false
			if len(r.games()) != 0 || inLobby() != 2 {
				t.Errorf("%s fails: started %v, in lobby: %d", name, r.games(), inLobby())
			}
		}

		repo.remove = true
		s.Leave(ctx, a)
		r.drop(s, a)
		repo.remove = false
		s.Leave(ctx, a)
		r.drop(s, b)
		if inLobby() != 0 {
			t.Errorf("in lobby: %d, want nobody", inLobby())
		}
	})
}

// slowRepo takes time to create a game: IDs of games are made from the time.
type slowRepo struct{ *storetest.Memory }

func (r slowRepo) CreateGame(ctx context.Context, g *db.GameModel) error {
	time.Sleep(time.Microsecond)
	return r.Memory.CreateGame(ctx, g)
}

func TestPlayersDoNotWaitForOtherGames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := slowRepo{storetest.NewMemory()}
		s, r := newService(t, repo)
		r.delay = 200 * time.Millisecond
		for range 40 {
			if err := repo.LobbyUpsert(t.Context(), repo.AddUser(1500), true, games.Durak); err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		s.startMatches(t.Context())
		if waited := time.Since(start); waited >= r.delay {
			t.Errorf("matchmaking waited %v for the announcements", waited)
		}
		time.Sleep(r.delay)
		synctest.Wait()
		if n := len(r.games()); n != 20 {
			t.Errorf("%d games announced in %v, want 20", n, r.delay)
		}
	})
}

func TestMatchmakerRunsPeriodically(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		repo := storetest.NewMemory()
		r := &recorder{}
		s := New(Config{Repo: repo, Engines: games.All(), Connections: r, Games: r, Tasks: tasks.NewGroup(ctx)})
		for _, rating := range []int{1500, 1700} {
			if err := repo.LobbyUpsert(ctx, repo.AddUser(rating), true, games.Durak); err != nil {
				t.Fatal(err)
			}
		}
		s.StartMatchmaker()
		s.StartMatchmaker() // the second call does nothing
		time.Sleep(25 * time.Second)
		synctest.Wait()
		if got := r.games(); len(got) != 0 {
			t.Errorf("started %v too early", got)
		}
		time.Sleep(10 * time.Second) // the allowed difference has grown, nobody touched the lobby
		synctest.Wait()
		if got := r.games(); len(got) != 1 {
			t.Errorf("started %v, want one game", got)
		}
		stop()
		synctest.Wait() // a leaked worker would fail the test
	})
}

func TestLobbyUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		repo := storetest.NewMemory()
		s, r := newService(t, repo)
		a, b, c := repo.AddUser(1500), repo.AddUser(2500), repo.AddUser(1500)
		want := func(what string, updates ...string) {
			t.Helper()
			time.Sleep(time.Second) // also long enough to start games
			synctest.Wait()
			slices.Sort(updates)
			if got := r.newUpdates(); !slices.Equal(got, updates) {
				t.Errorf("%s: sent %q, want %q", what, got, updates)
			}
		}

		r.setOnline(2)
		s.Join(ctx, a)
		s.Join(ctx, b)
		if got := r.newUpdates(); len(got) != 0 {
			t.Errorf("sent %q before the delay", got)
		}
		want("two changes are sent once", a+" 2/0", b+" 2/0")
		s.SetReady(ctx, a, true, "")
		want("a searches", a+" 2/1", b+" 2/1")
		s.SetReady(ctx, a, true, "")
		want("a repeats the request, only a gets a reply", a+" 2/1")
		s.Join(ctx, b)
		want("b has reconnected, a knows everything", b+" 2/1")
		r.setOnline(3)
		s.PlayerOnline()
		want("c has returned to a game", a+" 3/1", b+" 3/1")
		r.setOnline(2)
		r.drop(s, c)
		want("c loses the connection", a+" 2/1", b+" 2/1")
		s.SetReady(ctx, a, false, "")
		s.SetReady(ctx, b, true, "")
		want("the numbers are the same, but both expect a reply", a+" 2/1", b+" 2/1")
		s.Leave(ctx, b)
		want("b leaves the lobby, but stays connected", a+" 2/0")
		r.setOnline(1)
		r.drop(s, b)
		want("b disconnects", a+" 1/0")

		r.setOnline(3)
		s.Join(ctx, b)
		s.Join(ctx, c)
		want("three players", a+" 3/0", b+" 3/0", c+" 3/0")
		s.SetReady(ctx, a, true, "")
		s.SetReady(ctx, c, true, "")
		time.Sleep(updateDelay)
		synctest.Wait()
		r.newUpdates()
		want("a and c play and need no updates", b+" 3/0")
	})
}

// The last message of a player may be executed after the connection is lost.
func TestDisconnectedPlayerDoesNotEnterLobby(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		waiting := func() bool {
			in, err := t.s.inLobby(ctx, t.host)
			if err != nil {
				t.Fatal(err)
			}
			return in
		}
		t.r.setGone(t.host)
		t.s.Drop(ctx, t.host)
		for name, late := range map[string]func(){
			"search": func() { t.s.SetReady(ctx, t.host, true, "") },
			"invite": func() { t.s.CreateInvite(ctx, t.host, "") },
			"join":   func() { t.s.Join(ctx, t.host) },
		} {
			if late(); waiting() {
				t.Errorf("%s: a disconnected player is in the lobby", name)
			}
		}
		// The old connection is cleaned up after the player has returned
		t.r.setGone("")
		t.s.Join(ctx, t.host)
		t.s.Drop(ctx, t.host)
		if !waiting() {
			t.Error("the player who has returned is not in the lobby")
		}
	})
}
