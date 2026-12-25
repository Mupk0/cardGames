package play

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	gameLogic "github.com/Mupk0/cardsGo/internal/game"
)

func waitDone(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not finish", what)
	}
}

func isDone(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	case <-time.After(200 * time.Millisecond):
		return false
	}
}

// start runs fn in a goroutine and returns a channel closed when it is done.
func start(fn func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	return done
}

func TestConcurrentActionsKeepAllCards(t *testing.T) {
	ctx := context.Background()
	for i := range 15 {
		tb := newTable(t, setup{
			attacker: []string{"7H", "10D"}, defender: []string{"7S", "7C", "7D", "KC"}, deck: []string{"3C", "4C", "5C", "2H"},
			phase: gameLogic.PhaseDefend, table: map[string]string{"6S": "", "6C": "", "6D": ""},
		})
		before := tb.load()
		all := slices.Concat(before.Deck, before.Players[0].Hand, before.Players[1].Hand, []string{"6S", "6C", "6D"})
		before.TurnStartTime = time.Now().UTC().Add(-2 * svc.turnTimeout)
		if i%3 == 0 { // the turn expires at the same moment
			if err := repo.SaveGame(ctx, before); err != nil {
				t.Fatal(err)
			}
		}

		var wg sync.WaitGroup
		for _, action := range []func(){
			func() { tb.play(tb.defender, "7S", "6S") },
			func() { tb.play(tb.defender, "7C", "6C") },
			func() { tb.play(tb.defender, "7D", "6D") },
			func() { tb.play(tb.attacker, "7H", "") }, // fits only after a defence
			func() { svc.checkGameTimeout(ctx, tb.id) },
			func() {
				if i%3 == 1 {
					svc.Pickup(ctx, tb.defender)
				}
			},
		} {
			wg.Add(1)
			go func() { defer wg.Done(); action() }()
		}
		wg.Wait()

		after := tb.load()
		checkAllCardsPresent(t, after, all)
		if table := after.TableCards; i%3 == 2 && (table["6S"] != "7S" || table["6C"] != "7C" || table["6D"] != "7D") {
			t.Errorf("three defences: table %v", table)
		}
		if t.Failed() {
			t.Fatalf("attempt %d: %+v", i, after)
		}
	}
}

func TestActionsWaitForEachOther(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	expired := tb.load()
	expired.TurnStartTime = time.Now().UTC().Add(-2 * svc.turnTimeout)
	if err := repo.SaveGame(context.Background(), expired); err != nil {
		t.Fatal(err)
	}

	unlock := svc.lockGame(tb.id)
	played := start(func() { tb.play(tb.attacker, "6S", "") })
	timeout := start(func() { svc.checkGameTimeout(context.Background(), tb.id) })
	waitDone(t, timeout, "the timeout check of a busy game") // it must not delay other games
	if isDone(played) {
		t.Error("the move did not wait for the action in progress")
	}
	if g := tb.load(); len(g.PendingAttacks) != 0 || g.AttackerID != tb.attacker {
		t.Errorf("the game changed while it was locked: %+v", g)
	}
	unlock()
	waitDone(t, played, "the move")
	if g := tb.load(); len(g.PendingAttacks) != 1 {
		t.Errorf("pending = %v, want the played card", g.PendingAttacks)
	}
}

func TestFailedSaveIsRolledBack(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D", "10D"}, defender: []string{"7S", "8D"},
		phase: gameLogic.PhaseDefend, table: map[string]string{"6S": ""},
	})
	release := blockSaves(t, tb.id)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	svc.PlayCard(ctx, tb.defender, "7S", "6S")
	release()
	if got := readError(t, tb.defenderConn); got != "Error saving game state" {
		t.Errorf("error = %q", got)
	}
	tb.wantTurn(gameLogic.PhaseDefend, tb.defender, tb.attacker)

	// The same move must be possible again.
	svc.PlayCard(context.Background(), tb.defender, "7S", "6S")
	tb.wantTurn(gameLogic.PhaseAttack, tb.attacker, tb.attacker)
	if g := tb.load(); g.TableCards["6S"] != "7S" {
		t.Errorf("table = %v, want the card beaten", g.TableCards)
	}
}

func TestPickupAfterRestart(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D"}, defender: []string{"8D"},
		phase: gameLogic.PhasePickup, table: map[string]string{"6S": ""},
	})
	svc.clearGameState(tb.id)
	svc.Pickup(context.Background(), tb.defender)
	tb.wantHand(tb.defender, "8D", "6S")
}

func TestMetricsDoNotBlockGames(t *testing.T) {
	finished := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	active := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	svc.GiveUp(context.Background(), finished.attacker)
	svc.inMemory(finished.id) // a leftover that the cleanup must remove
	before := svc.Metrics()
	if before.FinishedGamesCount != 1 || before.ActiveGamesCount != before.TotalGamesCount-1 {
		t.Errorf("metrics = %+v, want one finished game", before)
	}

	release := blockFinishedQuery(t)
	metrics := start(func() { svc.Metrics() })
	if isDone(metrics) {
		t.Fatal("the query was expected to wait for the table")
	}
	if svc.states.TryLock() {
		svc.states.Unlock()
	} else {
		t.Error("game states are locked during the database query")
	}
	release()
	waitDone(t, metrics, "collecting metrics")

	svc.cleanupFinishedGames()
	states := svc.snapshotGameStates()
	if states[finished.id] != nil || states[active.id] == nil {
		t.Error("the cleanup must remove finished games only")
	}
}

func TestFinishedGameKeepsItsPlayers(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	svc.GiveUp(context.Background(), tb.attacker)
	for _, id := range []string{tb.attacker, tb.defender} {
		svc.RequestState(context.Background(), id, tb.id)
	}
	if n := len(tb.load().Players); n != 2 {
		t.Errorf("players in the finished game = %d, want 2", n)
	}
}
