package lobby

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/store/storetest"
)

func (r *recorder) newInvites() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	invites := r.invites
	r.invites = nil
	return invites
}

// inviteTest has a host, a guest and somebody else in the lobby.
type inviteTest struct {
	*testing.T
	repo               *failingRepo
	s                  *Service
	r                  *recorder
	host, guest, other string
}

func testInvites(t *testing.T, test func(*inviteTest)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		memory := storetest.NewMemory()
		repo := &failingRepo{Memory: memory}
		s, r := newService(t, repo)
		it := &inviteTest{t, repo, s, r, memory.AddUser(1500), memory.AddUser(2500), memory.AddUser(1500)}
		for _, id := range []string{it.host, it.guest, it.other} {
			s.Join(t.Context(), id)
		}
		test(it)
	})
}

func (t *inviteTest) wantInvites(what string, want ...string) {
	t.Helper()
	if got := t.r.newInvites(); !slices.Equal(got, want) {
		t.Errorf("%s: sent %q, want %q", what, got, want)
	}
}

func (t *inviteTest) wantGames(what string, n int) {
	t.Helper()
	time.Sleep(time.Second)
	synctest.Wait()
	if got := t.r.games(); len(got) != n {
		t.Fatalf("%s: started %v, want %d", what, got, n)
	}
}

func (t *inviteTest) wantCodes(want ...string) {
	t.Helper()
	if !slices.Equal(t.r.codes, want) {
		t.Errorf("errors = %q, want %q", t.r.codes, want)
	}
	t.r.codes = nil
}

func TestInviteStartsGame(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.SetReady(ctx, t.host, true, "")
		t.s.CreateInvite(ctx, t.host, "")
		code := t.r.code
		t.s.CreateInvite(ctx, t.host, "")
		t.s.AcceptInvite(ctx, t.host, code) // the host opens their own link
		if t.r.code != code {
			t.Errorf("the code has changed from %q to %q", code, t.r.code)
		}
		t.wantInvites("the host", t.host+" host=true", t.host+" host=true", t.host+" host=true")
		t.s.SetReady(ctx, t.other, true, "")
		t.wantGames("the invite has stopped the search of the host", 0)

		t.s.AcceptInvite(ctx, t.guest, code) // whatever the rating
		t.wantGames("the guest has come", 1)
		g, err := t.repo.LoadGame(ctx, t.r.games()[0])
		if err != nil {
			t.Fatal(err)
		}
		if !g.Unrated {
			t.Error("the game would change the ratings")
		}
		for _, id := range []string{t.host, t.guest} {
			if !slices.Contains(g.PlayerIDs, id) {
				t.Errorf("%s does not play", id)
			}
		}
		t.s.AcceptInvite(ctx, t.other, code)
		t.s.CreateInvite(ctx, t.host, "")
		t.wantCodes(apperr.InviteNotFound, apperr.AlreadyInGame)
	})
}

func TestInviteWaitsForPlayersWhoAreAway(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.CreateInvite(ctx, t.host, "")
		code := t.r.code
		t.r.drop(t.s, t.host)
		t.s.AcceptInvite(ctx, t.guest, code)
		t.wantGames("the host is away", 0)
		t.wantInvites("both wait", t.host+" host=true", t.guest+" host=false")
		t.s.AcceptInvite(ctx, t.other, code)
		t.wantCodes(apperr.InviteTaken)

		t.r.drop(t.s, t.guest)
		t.s.Join(ctx, t.host)
		t.wantInvites("the host is back, the guest is not", t.host+" host=true")
		t.s.Join(ctx, t.guest)
		t.wantGames("both are back", 1)
	})
}

func TestInviteOfGuestWhoLeftIsFree(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.CreateInvite(ctx, t.host, "")
		code := t.r.code
		t.r.drop(t.s, t.host)
		t.s.AcceptInvite(ctx, t.guest, code)
		t.r.drop(t.s, t.guest)
		t.s.AcceptInvite(ctx, t.other, code)
		t.s.Join(ctx, t.guest)
		t.s.Join(ctx, t.host)
		t.wantGames("another guest has come", 1)
		if id, _ := t.repo.Memory.GetActiveGameForPlayer(ctx, t.other); id == "" {
			t.Error("the second guest does not play")
		}
		t.wantCodes()
	})
}

func TestInviteCanBeClosed(t *testing.T) {
	for name, closeInvite := range map[string]func(*inviteTest){
		"cancelled":      func(t *inviteTest) { t.s.CancelInvite(t.Context(), t.host) },
		"logged out":     func(t *inviteTest) { t.s.Leave(t.Context(), t.host) },
		"search instead": func(t *inviteTest) { t.s.SetReady(t.Context(), t.host, true, "") },
		"another invite": func(t *inviteTest) { t.s.AcceptInvite(t.Context(), t.host, t.otherInvite()) },
	} {
		t.Run(name, func(t *testing.T) {
			testInvites(t, func(t *inviteTest) {
				ctx := t.Context()
				t.s.CreateInvite(ctx, t.host, "")
				code := t.r.code
				t.r.drop(t.s, t.host)
				t.s.AcceptInvite(ctx, t.guest, code)
				t.r.newInvites()
				closeInvite(t)
				if got := t.r.newInvites(); !slices.Contains(got, t.guest+" closed") {
					t.Errorf("sent %q, the guest is not told", got)
				}
				t.s.AcceptInvite(ctx, t.guest, code)
				t.wantCodes(apperr.InviteNotFound)
			})
		})
	}
}

func TestClosedInviteKeepsItsLink(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.StartMatchmaker()
		create := func(kind string) string {
			t.s.CreateInvite(ctx, t.host, kind)
			return t.r.code
		}
		code := create("")
		t.r.drop(t.s, t.host)
		t.s.AcceptInvite(ctx, t.guest, code)
		t.s.CancelInvite(ctx, t.host)
		t.s.Join(ctx, t.host)
		if again := create(""); again != code {
			t.Errorf("the link has changed from %q to %q", code, again)
		}
		t.wantGames("the guest has been told that the invite is closed", 0)
		t.s.SetReady(ctx, t.host, true, "")
		t.s.SetReady(ctx, t.host, false, "")

		time.Sleep(inviteLifetime - time.Minute)
		if again := create(""); again != code {
			t.Errorf("the link has changed from %q to %q after a search", code, again)
		}
		t.s.CancelInvite(ctx, t.host)
		time.Sleep(2 * time.Minute) // the first request counts
		renewed := create("")
		if renewed == code {
			t.Error("the link has not changed after its time")
		}
		t.s.CancelInvite(ctx, t.host)
		create("")
		t.s.AcceptInvite(ctx, t.guest, renewed)
		t.wantGames("the link works again", 1)
		if len(t.s.closedInvites) != 0 {
			t.Errorf("closed invites left: %v", t.s.closedInvites)
		}
		t.wantCodes()
	})
}

func (t *inviteTest) otherInvite() string {
	t.s.CreateInvite(t.Context(), t.other, "")
	return t.r.code
}

func TestInviteExpires(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.StartMatchmaker()
		t.s.CreateInvite(ctx, t.host, "")
		time.Sleep(inviteLifetime - time.Minute)
		synctest.Wait()
		t.wantInvites("in time", t.host+" host=true")
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		t.wantInvites("too late", t.host+" closed")
		t.s.AcceptInvite(ctx, t.guest, t.r.code)
		t.wantCodes(apperr.InviteNotFound)
	})
}

func TestInviteSurvivesDatabaseErrors(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.CreateInvite(ctx, t.host, "")
		code := t.r.code
		t.repo.upsert = true
		t.s.AcceptInvite(ctx, t.guest, code)
		t.repo.upsert = false
		t.wantCodes(apperr.ServerError)

		t.repo.invites = true
		t.s.CreateInvite(ctx, t.other, "")
		t.repo.invites = false
		t.wantCodes(apperr.ServerError)

		t.repo.save = true
		t.s.AcceptInvite(ctx, t.guest, code)
		t.wantGames("the game cannot be saved", 0)
		t.repo.save = false
		t.s.StartMatchmaker()
		time.Sleep(matchmakerInterval)
		t.wantGames("the matchmaker tries again", 1)
	})
}

func TestInviteSurvivesRestart(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.s.CreateInvite(ctx, t.host, "")
		t.r.drop(t.s, t.host)
		t.s.AcceptInvite(ctx, t.guest, t.r.code)
		t.r.drop(t.s, t.guest)

		s, r := newService(t.T, t.repo)
		s.StartMatchmaker()
		s.Join(ctx, t.guest)
		s.Join(ctx, t.host)
		time.Sleep(time.Second)
		synctest.Wait()
		if len(r.games()) != 1 {
			t.Errorf("started %v, want one game", r.games())
		}
		if left, _ := t.repo.ListInvites(ctx); len(left) != 0 {
			t.Errorf("invites left: %v", left)
		}
	})
}
