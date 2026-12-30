package lobby

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/games"
)

// otherKind is a second game for the tests. Its rules do not matter here.
const otherKind = "other"

func testKinds(t *testing.T, test func(*inviteTest)) {
	t.Helper()
	testInvites(t, func(t *inviteTest) {
		t.s.engines = games.All()
		t.s.engines[otherKind] = t.s.engines[games.Durak]
		test(t)
	})
}

func (t *inviteTest) wantKind(n int, kind string) {
	t.Helper()
	t.wantGames(kind, n)
	if g := t.load(t.r.games()[n-1]); g.Kind != kind {
		t.Errorf("started %q, want %q", g.Kind, kind)
	}
}

func TestOnlySearchersOfOneGameAreMatched(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.SetReady(ctx, t.host, true, otherKind)
		t.s.SetReady(ctx, t.other, true, "") // Durak
		t.wantGames("different games", 0)
		if want := map[string]int{otherKind: 1, games.Durak: 1}; !maps.Equal(t.r.searching, want) {
			t.Errorf("searching = %v, want %v", t.r.searching, want)
		}
		if got := t.r.newUpdates(); !slices.Contains(got, t.guest+" 0/1") {
			t.Errorf("updates = %q: the old field must count only Durak", got)
		}

		t.repo.SetSearchStart(t.host, time.Now().Add(-time.Hour))
		t.wantGames("not even after a long time", 0)
		t.s.SetReady(ctx, t.other, true, otherKind)
		t.wantKind(1, otherKind)
	})
}

func TestPlayersArePairedByTheRatingInTheirGame(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		t.repo.SetRating(t.other, games.TwentyOne, 1900)
		t.s.SetReady(ctx, t.other, true, games.TwentyOne)
		t.s.SetReady(ctx, t.host, true, games.TwentyOne)
		t.wantGames("equal only in Durak", 0)
		t.s.SetReady(ctx, t.guest, true, games.TwentyOne) // 1000 points more, but in Durak
		t.wantKind(1, games.TwentyOne)
		g := t.load(t.r.games()[0])
		if g.Unrated || !slices.Contains(g.PlayerIDs, t.host) || !slices.Contains(g.PlayerIDs, t.guest) {
			t.Errorf("game = %+v", g)
		}
	})
}

func TestChangeOfGameStartsTheSearchAgain(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		start := func() time.Time {
			entries, _ := t.repo.LobbyList(ctx)
			for _, e := range entries {
				if e.PlayerID == t.host {
					return e.SearchStartedAt
				}
			}
			return time.Time{}
		}
		t.s.SetReady(ctx, t.host, true, "")
		first := start()
		time.Sleep(time.Second)
		t.s.SetReady(ctx, t.host, true, games.Durak)
		if !start().Equal(first) {
			t.Error("a repeated request has started the search again")
		}
		t.s.SetReady(ctx, t.host, true, otherKind)
		if !start().After(first) {
			t.Error("the time of the search for another game counts")
		}
	})
}

func TestUnknownGameIsRefused(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.CreateInvite(ctx, t.host, "")
		t.r.newInvites()
		t.s.SetReady(ctx, t.host, true, "chess")
		t.s.CreateInvite(ctx, t.host, "chess")
		t.wantCodes(apperr.InvalidRequest, apperr.InvalidRequest)
		t.wantInvites("the invite stays")
		if t.s.inviteOf(t.host) == nil {
			t.Error("the invite is gone")
		}
	})
}

func TestInviteToAnotherGame(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.CreateInvite(ctx, t.host, "")
		durak := t.r.code
		t.s.CreateInvite(ctx, t.host, otherKind)
		code := t.r.code
		if code == durak {
			t.Error("the friend would come to another game with the old link")
		}
		t.s.CreateInvite(ctx, t.host, otherKind)
		if t.r.code != code {
			t.Error("a repeated request has changed the code")
		}
		t.s.AcceptInvite(ctx, t.guest, durak)
		t.wantCodes(apperr.InviteNotFound)
		t.r.drop(t.s, t.host)
		t.s.AcceptInvite(ctx, t.guest, code)
		if want := []string{games.Durak, otherKind, otherKind, otherKind}; !slices.Equal(t.r.kinds, want) {
			t.Errorf("kinds = %q, want %q", t.r.kinds, want)
		}
		t.s.Join(ctx, t.host)
		t.wantKind(1, otherKind)
	})
}

func TestRematchIsTheSameGame(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		t.playKind(otherKind, t.host, t.guest, true)
		t.s.OfferRematch(ctx, t.host)
		t.wantGames("one player wants", 0)
		t.s.OfferRematch(ctx, t.guest)
		t.wantKind(1, otherKind)
	})
}

func TestBotPlaysTheGameOfTheSearch(t *testing.T) {
	testKinds(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.botOfferDelay = time.Minute
		t.s.SetReady(ctx, t.host, true, otherKind)
		t.repo.SetSearchStart(t.host, time.Now().Add(-2*time.Minute))
		t.s.offerBot(ctx)
		t.s.AcceptBot(ctx, t.host, "")
		t.wantKind(1, otherKind)
	})
}
