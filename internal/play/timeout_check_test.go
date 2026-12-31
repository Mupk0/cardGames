package play

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
)

// expiredTable creates a game whose attacker has run out of time.
func expiredTable(t *testing.T) *table {
	t.Helper()
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	g := tb.load()
	g.TurnStartTime = time.Now().UTC().Add(-2 * svc.turnTimeout)
	saveGame(t, g)
	return tb
}

func waitForNextTurn(t *testing.T, tb *table) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if tb.load().CurrentPlayerID == tb.defender {
			return
		}
	}
	t.Error("the expired turn was not ended")
}

func TestOnlyExpiredGamesAreChecked(t *testing.T) {
	expired, finished := expiredTable(t), expiredTable(t)
	fresh := newTable(t, setup{attacker: []string{"6S"}, defender: []string{"7S"}})
	svc.GiveUp(context.Background(), finished.attacker)

	ids, err := svc.expiredGames(context.Background())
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

	waitDone(t, start(svc.checkAllGamesForTimeout), "the timeout check")
	waitForNextTurn(t, other)
	if slow.load().CurrentPlayerID != slow.attacker {
		t.Error("the slow game was expected to be waiting")
	}
	release()
	waitForNextTurn(t, slow)
}

// The first missed turn takes the whole time, and the next ones half of it, until the player moves.
func TestTurnTimeOfEveryGame(t *testing.T) {
	ctx := context.Background()
	for kind, want := range map[string][2]int{games.Durak: {30, 15}, games.TwentyOne: {20, 10}, games.Uno: {20, 10}, games.Poker: {30, 15}} {
		t.Run(kind, func(t *testing.T) {
			players := []string{createUser(t), createUser(t)}
			id := createKind(t, kind, players...)
			player := loadForPlay(t, id).CurrentPlayerID
			check := func(seconds int) {
				t.Helper()
				if got := svc.table(ctx, loadForPlay(t, id)).TurnTimeout; got != seconds {
					t.Errorf("turn time = %d, want %d", got, seconds)
				}
				for ago, expired := range map[int]bool{seconds - 1: false, seconds + 1: true} {
					g := loadForPlay(t, id)
					g.TurnStartTime = time.Now().UTC().Add(-time.Duration(ago) * time.Second)
					if err := repo.SaveGame(ctx, g.GameModel, db.GameEvent{Action: "test"}); err != nil {
						t.Fatal(err)
					}
					ids, err := svc.expiredGames(ctx)
					if err != nil {
						t.Fatal(err)
					}
					if slices.Contains(ids, id) != expired || svc.turnExpired(loadForPlay(t, id)) != expired {
						t.Errorf("after %d of %d seconds: found = %v, want %v", ago, seconds, !expired, expired)
					}
				}
			}
			gs := svc.inMemory(id)
			check(want[0])
			for _, opponent := range players {
				if opponent != player {
					gs.recordMissedTurn(opponent)
				}
			}
			check(want[0])
			for range maxMissedTurns - 1 {
				gs.recordMissedTurn(player)
				check(want[1])
			}
			turn := db.Turn{GameID: id, Kind: kind, PlayerID: player, Start: time.Now()}
			if got := svc.turnTime(turn, true); got != time.Duration(want[0])*time.Second {
				t.Errorf("turn time with the end of a deal to look at = %v", got)
			}
			gs.recordPlayedTurn(player)
			check(want[0])
		})
	}
}
