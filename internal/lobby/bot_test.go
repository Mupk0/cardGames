package lobby

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/store/storetest"
)

// newBotService has one player who has searched for longer than the delay.
func newBotService(t *testing.T) (*Service, *recorder, *storetest.Memory, string) {
	t.Helper()
	repo := storetest.NewMemory()
	s, r := newService(t, repo)
	s.botOfferDelay = time.Minute
	return s, r, repo, searchFor(t, repo, 61*time.Second)
}

func searchFor(t *testing.T, repo *storetest.Memory, d time.Duration) string {
	t.Helper()
	id := repo.AddUser(1500)
	if err := repo.LobbyUpsert(t.Context(), id, true, games.Durak); err != nil {
		t.Fatal(err)
	}
	repo.SetSearchStart(id, time.Now().Add(-d))
	return id
}

func (r *recorder) sent() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.invites)
}

func (r *recorder) errorCodes() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.codes)
}

func TestBotIsOfferedOnceInASearch(t *testing.T) {
	ctx := context.Background()
	s, r, repo, id := newBotService(t)
	searchFor(t, repo, 50*time.Second) // too early
	s.offerBot(ctx)
	s.offerBot(ctx)
	if got, want := r.sent(), []string{id + " bot"}; !slices.Equal(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}

	// The next search is another matter
	for _, ready := range []bool{false, true} {
		if err := repo.LobbyUpsert(ctx, id, ready, games.Durak); err != nil {
			t.Fatal(err)
		}
		s.offerBot(ctx)
	}
	if got := r.sent(); len(got) != 1 {
		t.Errorf("offered at the start of a search: %v", got)
	}
	repo.SetSearchStart(id, time.Now().Add(-70*time.Second))
	s.offerBot(ctx)
	if got := r.sent(); len(got) != 2 {
		t.Errorf("sent %v, want a new offer", got)
	}

	s.botOfferDelay = 0
	searchFor(t, repo, time.Hour)
	s.offerBot(ctx)
	if got := r.sent(); len(got) != 2 {
		t.Errorf("offered although it is turned off: %v", got)
	}
}

func TestAcceptBot(t *testing.T) {
	ctx := context.Background()
	s, r, repo, id := newBotService(t)
	s.AcceptBot(ctx, id, "")
	if got := r.errorCodes(); !slices.Equal(got, []string{apperr.BotUnavailable}) {
		t.Fatalf("errors = %v: the bot has not been offered yet", got)
	}

	s.offerBot(ctx)
	s.AcceptBot(ctx, id, "")
	gameID, err := repo.GetActiveGameForPlayer(ctx, id)
	if err != nil || gameID == "" {
		t.Fatalf("no game: %v", err)
	}
	g, err := repo.LoadGame(ctx, gameID)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Unrated || !slices.Contains(g.PlayerIDs, db.BotID) {
		t.Errorf("unrated=%v, players %v", g.Unrated, g.PlayerIDs)
	}
	if left, _ := repo.LobbyList(ctx); len(left) != 0 {
		t.Errorf("the search goes on: %v", left)
	}
	s.AcceptBot(ctx, id, "") // pressed twice
	if got := r.errorCodes(); len(got) != 1 {
		t.Errorf("errors = %v", got)
	}

	// The bot is not busy with the first game
	other := searchFor(t, repo, 2*time.Minute)
	s.offerBot(ctx)
	s.AcceptBot(ctx, other, "")
	if gameID, _ := repo.GetActiveGameForPlayer(ctx, other); gameID == "" {
		t.Error("the second player has no game")
	}
}

func TestOpponentFoundBeforeTheBotIsAccepted(t *testing.T) {
	ctx := context.Background()
	s, r, repo, id := newBotService(t)
	s.offerBot(ctx)
	searchFor(t, repo, 0)
	started, err := s.TryStartGames()
	if err != nil || len(started) != 1 {
		t.Fatalf("started %v, %v", started, err)
	}
	s.AcceptBot(ctx, id, "")
	if gameID, _ := repo.GetActiveGameForPlayer(ctx, id); gameID != started[0] {
		t.Errorf("game %s, want %s", gameID, started[0])
	}
	if got := r.errorCodes(); len(got) != 0 {
		t.Errorf("errors = %v", got)
	}
}

func TestNoRematchWithTheBot(t *testing.T) {
	ctx := context.Background()
	s, r, repo, id := newBotService(t)
	g := &db.GameModel{ID: "bot-game", Kind: "durak", PlayerIDs: []string{id, db.BotID}, Position: json.RawMessage(`{}`), Unrated: true}
	if err := repo.CreateGame(ctx, g); err != nil {
		t.Fatal(err)
	}
	g.Finished, g.WinnerID = true, id
	if err := repo.FinishGame(ctx, g, db.GameEvent{Action: "end_turn"}, id, nil); err != nil {
		t.Fatal(err)
	}
	s.OfferRematch(ctx, id)
	if got := r.errorCodes(); !slices.Equal(got, []string{apperr.RematchUnavailable}) {
		t.Errorf("errors = %v", got)
	}
}

func TestBotWithoutASearch(t *testing.T) {
	ctx := context.Background()
	repo := storetest.NewMemory()
	s, r := newService(t, repo) // the bot is never offered here
	id := repo.AddUser(1500)
	s.AcceptBot(ctx, id, "chess")
	if got := r.errorCodes(); !slices.Equal(got, []string{apperr.InvalidRequest}) {
		t.Fatalf("errors = %v", got)
	}
	s.AcceptBot(ctx, id, games.TwentyOne)
	gameID, err := repo.GetActiveGameForPlayer(ctx, id)
	if err != nil || gameID == "" {
		t.Fatalf("no game: %v", err)
	}
	g, err := repo.LoadGame(ctx, gameID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Kind != games.TwentyOne || !g.Unrated || !slices.Contains(g.PlayerIDs, db.BotID) {
		t.Errorf("game = %+v", g)
	}
	s.AcceptBot(ctx, id, games.Durak)
	if got := r.errorCodes(); !slices.Equal(got[1:], []string{apperr.AlreadyInGame}) {
		t.Errorf("errors = %v", got)
	}
}

func TestBotReplacesASearch(t *testing.T) {
	ctx := context.Background()
	s, _, repo, id := newBotService(t) // searches for Durak
	s.AcceptBot(ctx, id, games.TwentyOne)
	gameID, _ := repo.GetActiveGameForPlayer(ctx, id)
	g, err := repo.LoadGame(ctx, gameID)
	if err != nil || g.Kind != games.TwentyOne {
		t.Fatalf("game = %+v, %v", g, err)
	}
	if left, _ := repo.LobbyList(ctx); len(left) != 0 {
		t.Errorf("the search goes on: %v", left)
	}
}
