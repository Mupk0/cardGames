package play

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/message"
)

func detachConn(playerID string) {
	conns.mu.Lock()
	defer conns.mu.Unlock()
	delete(conns.inboxes, playerID)
}

func offline(players []message.Player, playerID string) bool {
	for _, p := range players {
		if p.ID == playerID {
			return p.Offline
		}
	}
	return false
}

func TestOthersSeeLostConnection(t *testing.T) {
	ctx := context.Background()
	s := newTestService()
	s.awayDelay = 20 * time.Millisecond
	id, attacker, defender := createGame(t, []string{"9S", "9C"}, []string{"10S", "7D"}, []string{"QC", "2H"})
	watcher := createUser(t)
	in, watching := attachConn(t, defender), attachConn(t, watcher)
	attachConn(t, attacker)
	s.Watch(ctx, watcher, id)
	readWatched(t, watching)

	detachConn(attacker)
	s.ConnectionLost(attacker)
	if msg := readState(t, in); !offline(msg.Players, attacker) || offline(msg.Players, defender) {
		t.Errorf("players = %+v, want only the attacker offline", msg.Players)
	}
	if msg, _ := readWatched(t, watching); !offline(msg.Players, attacker) {
		t.Errorf("the watcher sees %+v", msg.Players)
	}
	s.ConnectionLost(attacker) // told already
	nothingMore(t, in)

	back := attachConn(t, attacker)
	if !s.Resume(ctx, attacker) {
		t.Fatal("no game to resume")
	}
	readState(t, back)
	if msg := readState(t, in); offline(msg.Players, attacker) {
		t.Error("the attacker is still offline")
	}
	readWatched(t, watching)
	nothingMore(t, in)
	nothingMore(t, back)
}

func TestShortLossOfConnectionIsNotShown(t *testing.T) {
	s := newTestService()
	s.awayDelay = 20 * time.Millisecond
	_, attacker, defender := createGame(t, []string{"9S"}, []string{"10S"}, nil)
	in := attachConn(t, defender)
	s.ConnectionLost(attacker)
	attachConn(t, attacker)
	nothingMore(t, in)
}

// After a restart nobody is known to be away: the first player who returns waits for the other one.
func TestAbsentOpponentIsNoticedOnResume(t *testing.T) {
	s := newTestService()
	s.awayDelay = 20 * time.Millisecond
	_, attacker, defender := createGame(t, []string{"9S"}, []string{"10S"}, nil)
	in := attachConn(t, defender)
	s.Resume(context.Background(), defender)
	if msg := readState(t, in); offline(msg.Players, attacker) {
		t.Error("the attacker is offline at once")
	}
	if msg := readState(t, in); !offline(msg.Players, attacker) {
		t.Error("the attacker is not offline")
	}
}

func TestLostConnectionWithoutGame(t *testing.T) {
	s := newTestService()
	s.awayDelay = 0
	player := createUser(t)
	s.ConnectionLost(player)
	<-s.tasks.Close()
	if n := len(s.snapshotGameStates()); n != 0 {
		t.Errorf("%d games in memory", n)
	}
}

// Only turns that begin after a while are short: a lost network has time to come back.
func TestAwayPlayerHasLessTime(t *testing.T) {
	ctx := context.Background()
	s := newTestService()
	tb := newTable(t, setup{attacker: []string{"6S", "9D"}, defender: []string{"7S", "8D"}})
	limit := func() int { return s.table(ctx, loadForPlay(t, tb.id)).TurnTimeout }
	expired := func() bool {
		ids, err := s.expiredGames(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, tb.id) && s.turnExpired(loadForPlay(t, tb.id))
	}
	startTurn := func(ago time.Duration) {
		g := tb.load()
		g.TurnStartTime = time.Now().UTC().Add(-ago)
		saveGame(t, g)
	}
	gs := s.inMemory(tb.id)
	awayFor := func(playerID string, d time.Duration) {
		gs.away = map[string]time.Time{playerID: time.Now().Add(-d)}
	}

	startTurn(11 * time.Second)
	if limit() != 30 || expired() {
		t.Error("a connected player has less time")
	}
	awayFor(tb.attacker, 25*time.Second)
	if limit() != 30 || expired() {
		t.Error("the turn began before the player had been away for long")
	}
	awayFor(tb.defender, time.Hour)
	if limit() != 30 || expired() {
		t.Error("the turn is not the one of the player who is away")
	}
	awayFor(tb.attacker, 40*time.Second)
	if limit() != 10 || !expired() {
		t.Error("the turn of an absent player is not short")
	}

	// They come back in time and get the usual turn
	in := attachConn(t, tb.attacker)
	s.Resume(ctx, tb.attacker)
	if msg := readState(t, in); msg.TurnTimeout != 30 {
		t.Errorf("turn timeout after the return = %d", msg.TurnTimeout)
	}
	if expired() {
		t.Error("the turn has expired after the return")
	}
}
