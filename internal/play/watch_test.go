package play

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/message"
)

func readWatched(t *testing.T, in *inbox) (message.GameState, string) {
	t.Helper()
	raw := in.next(t)
	var msg message.GameState
	if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != "watch_state" {
		t.Fatalf("message = %s, want watch_state", raw)
	}
	return msg, string(raw)
}

func nothingMore(t *testing.T, in *inbox) {
	t.Helper()
	select {
	case raw := <-in.messages:
		t.Errorf("unexpected message %s", raw)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestWatcherSeesNoHiddenCards(t *testing.T) {
	ctx := context.Background()
	// Nothing in the defender's hand beats the attack
	id, attacker, defender := createGame(t, []string{"9S", "9C", "KD"}, []string{"6S", "7D", "8D"}, []string{"QC", "2H"})
	watcher := createUser(t)
	in := attachConn(t, watcher)

	svc.Watch(ctx, watcher, id)
	first, raw := readWatched(t, in)
	if len(first.Hand) != 0 || len(first.Players) != 2 || first.Players[0].HandSize != 3 || first.Players[0].ID > first.Players[1].ID {
		t.Errorf("state = %+v", first)
	}
	playCard(ctx, svc, attacker, "9S", "")
	selected, more := readWatched(t, in)
	raw += more
	if len(selected.PendingAttacks) != 0 || selected.PendingAttacksCount != 1 {
		t.Errorf("selected cards = %v, %d", selected.PendingAttacks, selected.PendingAttacksCount)
	}
	for _, card := range []string{"9S", "9C", "KD", "6S", "7D", "8D", "QC"} {
		if strings.Contains(raw, `"`+card+`"`) {
			t.Errorf("the watcher is told about %s", card)
		}
	}

	endTurn(ctx, svc, attacker)
	if attacked, _ := readWatched(t, in); attacked.Phase != "defend" || len(attacked.TableCards) != 1 {
		t.Errorf("phase = %s, table = %v; that there is nothing to beat with is a secret", attacked.Phase, attacked.TableCards)
	}
	if n := svc.inMemory(id).missedTurnCount(watcher); n != 0 {
		t.Errorf("missed turns = %d", n)
	}

	svc.StopWatching(watcher)
	pickUp(ctx, svc, defender)
	nothingMore(t, in)
}

func TestWatchingEndsWithTheGame(t *testing.T) {
	ctx := context.Background()
	id, attacker, _ := createGame(t, []string{"9S"}, []string{"6S"}, []string{"2H"})
	watcher := createUser(t)
	in := attachConn(t, watcher)
	attachConn(t, attacker)
	svc.Watch(ctx, watcher, id)
	readWatched(t, in)

	svc.GiveUp(ctx, attacker)
	if last, _ := readWatched(t, in); !last.Finished || last.Winner != attacker || last.FinishReason != message.FinishReasonGiveUp {
		t.Errorf("last state = %+v", last)
	}
	if len(svc.watchers.of(id)) > 0 || svc.watchers.count() > 0 {
		t.Error("the watcher is not forgotten")
	}
	svc.Watch(ctx, watcher, id)
	if msg := readError(t, in); msg != "Game is finished" {
		t.Errorf("error = %q", msg)
	}
}

func TestWatchRefused(t *testing.T) {
	ctx := context.Background()
	id, attacker, _ := createGame(t, []string{"9S"}, []string{"6S"}, []string{"2H"})
	private, _, _ := createGame(t, []string{"9S"}, []string{"6S"}, []string{"2H"})
	makeUnrated(t, private)
	watcher := createUser(t)
	in, player := attachConn(t, watcher), attachConn(t, attacker)

	for _, gameID := range []string{private, "unknown"} {
		svc.Watch(ctx, watcher, gameID)
		if msg := readError(t, in); msg != "Game not found" {
			t.Errorf("%s: error = %q", gameID, msg)
		}
	}
	svc.Watch(ctx, attacker, id)
	if msg := readError(t, player); !strings.Contains(msg, "while playing") {
		t.Errorf("error = %q", msg)
	}

	svc.ListGames(ctx, watcher)
	var list message.Games
	if err := json.Unmarshal(in.next(t), &list); err != nil || list.Type != "games" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	found := false
	for _, g := range list.Games {
		found = found || g.GameID == id
		if g.GameID == private {
			t.Error("a private game is listed")
		}
		if g.GameID == id && (len(g.Players) != 2 || g.Players[0].Rating != 1500 || g.DeckSize != 1 || g.Kind != "durak") {
			t.Errorf("game = %+v", g)
		}
	}
	if !found && len(list.Games) < maxListedGames {
		t.Error("the game is not listed")
	}
	if list.CountByKind["durak"] < 1 {
		t.Errorf("numbers = %v", list.CountByKind)
	}
}

// The players' own game takes them away from the one they watch.
func TestNewGameEndsWatching(t *testing.T) {
	ctx := context.Background()
	watched, attacker, _ := createGame(t, []string{"9S", "KD"}, []string{"6S"}, []string{"2H"})
	watcher := createUser(t)
	in := attachConn(t, watcher)
	svc.Watch(ctx, watcher, watched)
	readWatched(t, in)
	if n := svc.watchers.count(); n != 1 {
		t.Fatalf("watchers = %d", n)
	}
	own, a, _ := createGame(t, []string{"9S"}, []string{"6S"}, []string{"2H"})
	svc.watchers.add(a, watched)
	svc.AnnounceNewGame(ctx, own)
	inA := attachConn(t, a)
	playCard(ctx, svc, attacker, "9S", "")
	readWatched(t, in)
	nothingMore(t, inA)
	svc.StopWatching(watcher)
}

func TestWatchers(t *testing.T) {
	var w watchers
	check := func(gameID string, want ...string) {
		t.Helper()
		if got := slices.Sorted(slices.Values(w.of(gameID))); !slices.Equal(got, want) {
			t.Errorf("%s is watched by %v, want %v", gameID, got, want)
		}
	}
	w.remove("a") // watches nothing
	check("one")
	w.add("a", "one")
	w.add("a", "one")
	w.add("b", "one")
	w.add("c", "two")
	check("one", "a", "b")
	w.add("a", "two") // instead of the first game
	check("one", "b")
	check("two", "a", "c")
	w.remove("b")
	check("one")
	w.removeGame("two")
	check("two")
	if w.count() != 0 || len(w.byGame) != 0 {
		t.Errorf("left: %v, %v", w.gameOf, w.byGame)
	}
}
