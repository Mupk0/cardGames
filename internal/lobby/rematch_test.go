package lobby

import (
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
)

// play lets two players finish a game and return to the lobby.
func (t *inviteTest) play(winner, loser string, rated bool) {
	t.Helper()
	t.playKind(games.Durak, winner, loser, rated)
}

func (t *inviteTest) playKind(kind, winner, loser string, rated bool) {
	t.Helper()
	ctx := t.Context()
	if err := t.repo.LobbyUpsert(ctx, winner, false, ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond) // another ID
	id, err := t.s.startTwoPlayerGame(ctx, kind, winner, loser, rated)
	if err != nil {
		t.Fatal(err)
	}
	t.finish(id, loser)
}

func (t *inviteTest) finish(gameID, loser string) {
	t.Helper()
	g := t.load(gameID)
	g.Finished, g.WinnerID = true, loser
	if err := t.repo.FinishGame(t.Context(), g, db.GameEvent{Action: "test"}, loser, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range g.PlayerIDs {
		t.s.Join(t.Context(), id)
	}
}

func (t *inviteTest) load(gameID string) *db.GameModel {
	t.Helper()
	g, err := t.repo.LoadGame(t.Context(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestRematchStartsWhenBothWant(t *testing.T) {
	for _, rated := range []bool{true, false} {
		testInvites(t, func(t *inviteTest) {
			ctx := t.Context()
			t.play(t.host, t.guest, rated)
			t.s.OfferRematch(ctx, t.host)
			t.s.OfferRematch(ctx, t.host) // repeated
			t.wantInvites("offer", t.host+" rematch offered", t.guest+" rematch received", t.host+" rematch offered")
			t.wantGames("one player wants", 0)
			t.s.OfferRematch(ctx, t.guest)
			t.wantGames("both want", 1)
			if g := t.load(t.r.games()[0]); g.Unrated == rated {
				t.Errorf("unrated = %t, although the last game was rated: %t", g.Unrated, rated)
			}
			t.s.OfferRematch(ctx, t.host)
			t.wantCodes(apperr.AlreadyInGame)
		})
	}
}

func TestRematchNeedsLastOpponent(t *testing.T) {
	for name, prepare := range map[string]func(*inviteTest){
		"no games":                    func(*inviteTest) {},
		"long ago":                    func(t *inviteTest) { t.play(t.host, t.guest, true); time.Sleep(rematchTime) },
		"the opponent has left":       func(t *inviteTest) { t.play(t.host, t.guest, true); t.r.drop(t.s, t.guest) },
		"the opponent played another": func(t *inviteTest) { t.play(t.host, t.guest, true); t.play(t.guest, t.other, true) },
	} {
		t.Run(name, func(t *testing.T) {
			testInvites(t, func(t *inviteTest) {
				prepare(t)
				t.s.OfferRematch(t.Context(), t.host)
				t.wantCodes(apperr.RematchUnavailable)
				t.wantInvites("nobody is asked")
			})
		})
	}
}

func TestRematchOfferEnds(t *testing.T) {
	for name, end := range map[string]func(*inviteTest, string){
		"declined":       func(t *inviteTest, id string) { t.s.DeclineRematch(t.Context(), id) },
		"disconnected":   func(t *inviteTest, id string) { t.r.drop(t.s, id) },
		"reconnected":    func(t *inviteTest, id string) { t.s.Join(t.Context(), id) },
		"logged out":     func(t *inviteTest, id string) { t.s.Leave(t.Context(), id) },
		"searches":       func(t *inviteTest, id string) { t.s.SetReady(t.Context(), id, true, "") },
		"invites others": func(t *inviteTest, id string) { t.s.CreateInvite(t.Context(), id, "") },
	} {
		t.Run(name, func(t *testing.T) {
			testInvites(t, func(t *inviteTest) {
				t.play(t.host, t.guest, true)
				for _, pair := range [][2]string{{t.host, t.guest}, {t.guest, t.host}} {
					t.s.OfferRematch(t.Context(), t.host)
					t.r.newInvites()
					end(t, pair[0])
					got := t.r.newInvites()
					if len(got) == 0 || got[0] != pair[1]+" rematch closed" {
						t.Errorf("sent %q, the other player is not told", got)
					}
					t.s.Join(t.Context(), pair[0])
					t.s.CancelInvite(t.Context(), pair[0])
				}
				t.wantGames("nobody has agreed", 0)
			})
		})
	}
}

func TestRematchOfferEndsWhenOpponentIsMatched(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.play(t.host, t.guest, true)
		t.s.SetReady(ctx, t.guest, true, "")
		t.s.OfferRematch(ctx, t.host)
		t.r.newInvites()
		time.Sleep(time.Millisecond)
		if _, err := t.s.startTwoPlayerGame(ctx, games.Durak, t.guest, t.other, true); err != nil {
			t.Fatal(err)
		}
		t.s.closeStaleRematches(ctx)
		t.wantInvites("the opponent plays", t.host+" rematch closed")
	})
}

func TestRematchOfferExpires(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		t.play(t.host, t.guest, true)
		t.s.OfferRematch(ctx, t.host)
		t.s.DeclineRematch(ctx, t.host)
		time.Sleep(rematchAnswerTime / 2)
		t.s.OfferRematch(ctx, t.host)
		t.r.newInvites()
		time.Sleep(rematchAnswerTime * 3 / 4) // the time of the first offer does not end the second one
		t.wantInvites("there is still time")
		time.Sleep(rematchAnswerTime / 2)
		t.wantInvites("no answer", t.host+" rematch closed", t.guest+" rematch expired")
		t.wantGames("nobody has agreed", 0)
	})
}

func TestRefusedRematchIsNotOfferedForever(t *testing.T) {
	testInvites(t, func(t *inviteTest) {
		ctx := t.Context()
		offer := func() {
			t.s.OfferRematch(ctx, t.host)
			t.s.DeclineRematch(ctx, t.guest)
		}
		t.play(t.host, t.guest, true)
		for range maxRematchOffers {
			offer()
		}
		t.wantCodes()
		t.r.newInvites()
		offer()
		t.wantInvites("one too many")
		t.wantCodes(apperr.RematchUnavailable)
		t.s.OfferRematch(ctx, t.guest) // the opponent still can
		t.wantInvites("the other player", t.guest+" rematch offered", t.host+" rematch received")
		time.Sleep(time.Millisecond) // another ID
		t.s.OfferRematch(ctx, t.host)
		t.wantGames("both want", 1)
		t.finish(t.r.games()[0], t.host)
		t.r.newInvites()
		t.s.OfferRematch(ctx, t.host)
		t.wantInvites("after another game", t.host+" rematch offered", t.guest+" rematch received")
	})
}
