package play

import (
	"context"
	"testing"
	"time"

	"github.com/Mupk0/cardsGo/internal/message"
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
