//go:build integration

package ws

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/db"
)

// expiredTable creates a game whose attacker has run out of time.
func expiredTable(t *testing.T) *table {
	t.Helper()
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	g := tb.load()
	g.TurnStartTime = time.Now().UTC().Add(-2 * wsConfig.TurnTimeoutDuration)
	if err := db.SaveGame(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	return tb
}

func waitForNextTurn(t *testing.T, tb *table) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if tb.load().AttackerID == tb.defender {
			return
		}
	}
	t.Error("the expired turn was not ended")
}

func TestOnlyExpiredGamesAreChecked(t *testing.T) {
	expired, finished := expiredTable(t), expiredTable(t)
	fresh := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	handleGiveUp(context.Background(), finished.attacker)

	ids, err := db.GetExpiredGames(context.Background(), time.Now().Add(-wsConfig.TurnTimeoutDuration))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(ids, expired.id) {
		t.Error("the expired game was not found")
	}
	if slices.Contains(ids, finished.id) || slices.Contains(ids, fresh.id) {
		t.Error("finished games and games with time left must not be checked")
	}
}

func TestSlowGameDoesNotDelayOtherTimeouts(t *testing.T) {
	slow, other := expiredTable(t), expiredTable(t)
	release := blockSaves(t, slow.id)

	waitDone(t, start(checkAllGamesForTimeout), "the timeout check")
	waitForNextTurn(t, other)
	if slow.load().AttackerID != slow.attacker {
		t.Error("the slow game was expected to be waiting")
	}
	release()
	waitForNextTurn(t, slow)
}

func TestMoveKeepsConnectedFlag(t *testing.T) {
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	g := tb.load()
	want := !findPlayerInGame(g, tb.defender).Connected
	if err := db.UpdatePlayerConnected(context.Background(), tb.defender, want); err != nil {
		t.Fatal(err)
	}
	// The game was loaded before the flag changed.
	if err := db.SaveGame(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	if got := findPlayerInGame(tb.load(), tb.defender).Connected; got != want {
		t.Error("saving the game overwrote the connected flag")
	}
}
