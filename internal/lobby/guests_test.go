package lobby

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mupk0/cardGames/internal/games"
	"github.com/Mupk0/cardGames/internal/store/storetest"
)

func TestGuestsPlayOnlyWithGuests(t *testing.T) {
	ctx := t.Context()
	repo := storetest.NewMemory()
	s, _ := newService(t, repo)
	guest, player := repo.AddGuest(), repo.AddUser(1500)
	for _, id := range []string{guest, player} {
		if err := repo.LobbyUpsert(ctx, id, true, games.Durak); err != nil {
			t.Fatal(err)
		}
		repo.SetSearchStart(id, time.Now().Add(-time.Hour)) // when any opponent would do
	}
	if ids, err := s.TryStartGames(); err != nil || len(ids) != 0 {
		t.Fatalf("a guest got a registered opponent: %v, %v", ids, err)
	}

	pairs := map[string]string{guest: repo.AddGuest(), player: repo.AddUser(1500)}
	for _, id := range pairs {
		if err := repo.LobbyUpsert(ctx, id, true, games.Durak); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.TryStartGames()
	if err != nil || len(ids) != 2 {
		t.Fatalf("started %v, %v, want two games", ids, err)
	}
	for _, id := range ids {
		g, err := repo.LoadGame(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		ofGuests := slices.Contains(g.PlayerIDs, guest)
		if g.Unrated != ofGuests {
			t.Errorf("guests: %v, unrated: %v", ofGuests, g.Unrated)
		}
		first := player
		if ofGuests {
			first = guest
		}
		if !slices.Contains(g.PlayerIDs, first) || !slices.Contains(g.PlayerIDs, pairs[first]) {
			t.Errorf("players = %v", g.PlayerIDs)
		}
	}
}

func TestGuestsAreOfferedTheBotEarlier(t *testing.T) {
	ctx := t.Context()
	s, r, repo, player := newBotService(t)
	waiting := func(d time.Duration) string {
		id := repo.AddGuest()
		if err := repo.LobbyUpsert(ctx, id, true, games.Durak); err != nil {
			t.Fatal(err)
		}
		repo.SetSearchStart(id, time.Now().Add(-d))
		return id
	}
	guest := waiting(guestBotOfferDelay + time.Second)
	waiting(guestBotOfferDelay - 5*time.Second)
	searchFor(t, repo, guestBotOfferDelay+time.Second)
	s.offerBot(ctx)
	got, want := r.sent(), []string{guest + " bot", player + " bot"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}

	early := waiting(6 * time.Second)
	s.botOfferDelay = 5 * time.Second // shorter than that of guests
	s.offerBot(ctx)
	if !slices.Contains(r.sent(), early+" bot") {
		t.Error("a short delay does not apply to guests")
	}
	s.botOfferDelay = 0
	never := waiting(time.Hour)
	s.offerBot(ctx)
	if slices.Contains(r.sent(), never+" bot") {
		t.Error("offered although it is turned off")
	}
}

func TestSearchesAreCountedApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		repo := storetest.NewMemory()
		s, r := newService(t, repo)
		guest, player := repo.AddGuest(), repo.AddUser(1500)
		r.setOnline(2)
		s.Join(ctx, guest)
		s.Join(ctx, player)
		s.SetReady(ctx, player, true, "")
		time.Sleep(time.Second)
		synctest.Wait()
		want := []string{guest + " 2/0", player + " 2/1"}
		slices.Sort(want)
		if got := r.newUpdates(); !slices.Equal(got, want) {
			t.Errorf("sent %q, want %q", got, want)
		}
	})
}
