//go:build integration

package ws

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	gameLogic "github.com/example/cardgame-backend/internal/game"
	"github.com/gorilla/websocket"
)

// blockSaves makes every attempt to save the game wait until release is called; reading still works.
func blockSaves(t *testing.T, gameID string) (release func()) {
	t.Helper()
	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(func() { _ = tx.Rollback() })
	t.Cleanup(release)
	if _, err := tx.Exec(`SELECT 1 FROM games WHERE id = $1 FOR UPDATE`, gameID); err != nil {
		t.Fatal(err)
	}
	return release
}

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
			attacker: []string{"9D", "10D"}, defender: []string{"7S", "7C", "7D", "KC"}, deck: []string{"3C", "4C", "5C", "2H"},
			phase: gameLogic.PhaseDefend, table: map[string]string{"6S": "", "6C": "", "6D": ""},
		})
		before := tb.load()
		all := slices.Concat(before.Deck, before.Players[0].Hand, before.Players[1].Hand, []string{"6S", "6C", "6D"})
		before.TurnStartTime = time.Now().UTC().Add(-2 * wsConfig.TurnTimeoutDuration)
		if i%3 == 0 { // the turn expires at the same moment
			if err := db.SaveGame(ctx, before); err != nil {
				t.Fatal(err)
			}
		}

		var wg sync.WaitGroup
		for _, action := range []func(){
			func() { tb.play(tb.defender, "7S", "6S") },
			func() { tb.play(tb.defender, "7C", "6C") },
			func() { tb.play(tb.defender, "7D", "6D") },
			func() { checkGameTimeout(ctx, tb.id) },
			func() {
				if i%3 == 1 {
					handlePickup(ctx, tb.defender)
				}
			},
		} {
			wg.Add(1)
			go func() { defer wg.Done(); action() }()
		}
		wg.Wait()

		after := tb.load()
		checkAllCardsPresent(t, after, all)
		if i%3 == 2 && (len(after.DiscardedCards) != 6 || after.AttackerID != tb.defender) {
			t.Errorf("three defences: discarded %v, attacker %s", after.DiscardedCards, after.AttackerID)
		}
		if t.Failed() {
			t.Fatalf("attempt %d: %+v", i, after)
		}
	}
}

func TestActionsWaitForEachOther(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	expired := tb.load()
	expired.TurnStartTime = time.Now().UTC().Add(-2 * wsConfig.TurnTimeoutDuration)
	if err := db.SaveGame(context.Background(), expired); err != nil {
		t.Fatal(err)
	}

	unlock := lockGame(tb.id)
	played := start(func() { tb.play(tb.attacker, "6S", "") })
	timeout := start(func() { checkGameTimeout(context.Background(), tb.id) })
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
	move := WebSocketMessage{"card": "7S", "attack_card": "6S"}
	handlePlayCard(ctx, tb.defender, move)
	release()
	if got := readError(t, tb.defenderConn); got != "Error saving game state" {
		t.Errorf("error = %q", got)
	}
	tb.wantTurn(gameLogic.PhaseDefend, tb.defender, tb.attacker)

	// The same move must be possible again.
	handlePlayCard(context.Background(), tb.defender, move)
	tb.wantTurn(gameLogic.PhaseAttack, tb.defender, tb.defender)
	if g := tb.load(); len(g.DiscardedCards) != 2 {
		t.Errorf("discarded = %v, want both cards", g.DiscardedCards)
	}
}

func TestPickupAfterRestart(t *testing.T) {
	tb := newTable(t, setup{
		attacker: []string{"9D"}, defender: []string{"8D"},
		phase: gameLogic.PhasePickup, table: map[string]string{"6S": ""},
	})
	clearGameState(tb.id)
	handlePickup(context.Background(), tb.defender)
	tb.wantHand(tb.defender, "8D", "6S")
}

func TestMetricsDoNotBlockGames(t *testing.T) {
	finished := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	active := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	g := finished.load()
	handleGiveUp(context.Background(), finished.attacker)
	ensureGameStateInitialized(finished.id, g) // a leftover that the cleanup must remove
	before := GetGameStateMetrics()
	if before.FinishedGamesCount != 1 || before.ActiveGamesCount != before.TotalGamesCount-1 {
		t.Errorf("metrics = %+v, want one finished game", before)
	}

	tx, err := db.Conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() { _ = tx.Rollback() })
	defer release()
	if _, err := tx.Exec(`LOCK TABLE games IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	metrics := start(func() { GetGameStateMetrics() })
	if isDone(metrics) {
		t.Fatal("the query was expected to wait for the table")
	}
	if gameStates.TryLock() {
		gameStates.Unlock()
	} else {
		t.Error("game states are locked during the database query")
	}
	release()
	waitDone(t, metrics, "collecting metrics")

	cleanupFinishedGames()
	states := snapshotGameStates()
	if states[finished.id] != nil || states[active.id] == nil {
		t.Error("the cleanup must remove finished games only")
	}
}

func TestFinishedGameKeepsItsPlayers(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	handleGiveUp(context.Background(), tb.attacker)
	for _, id := range []string{tb.attacker, tb.defender} {
		handleGetGameState(context.Background(), id, tb.id)
	}
	if n := len(tb.load().Players); n != 2 {
		t.Errorf("players in the finished game = %d, want 2", n)
	}
}

func TestShutdownCompletesActions(t *testing.T) {
	t.Cleanup(func() {
		tasks.mu.Lock()
		defer tasks.mu.Unlock()
		tasks.closed = false
	})
	url := startServer(t)
	gameID, attacker, defender := createGame(t, []string{"6S", "9D"}, []string{"7S", "8D"}, nil)
	conns := []*websocket.Conn{dial(t, url, attacker), dial(t, url, defender)}
	for _, c := range conns {
		readState(t, c)
	}

	release := blockSaves(t, gameID)
	send(t, conns[0], `{"type":"play_card","card":"6S"}`)
	time.Sleep(200 * time.Millisecond) // the move is being saved

	short, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := Shutdown(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("shutdown = %v, want it to wait for the move", err)
	}
	for _, c := range conns {
		wantClosed(t, c, websocket.CloseServiceRestart)
	}
	_, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("new connection during shutdown: %v, %v, want 503", resp, err)
	}

	release()
	long, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := Shutdown(long); err != nil {
		t.Fatal(err)
	}
	if g := loadGame(t, gameID); !slices.Equal(g.PendingAttacks, []string{"6S"}) {
		t.Errorf("pending = %v: the move was lost", g.PendingAttacks)
	}
}
