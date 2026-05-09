package lobby

import (
	"testing"
	"time"

	"github.com/example/cardgame-backend/internal/db"
)

func TestMaxRatingDelta(t *testing.T) {
	if d := maxRatingDelta(0); d != 50 {
		t.Fatalf("zero wait: got %d", d)
	}
	if d := maxRatingDelta(10 * time.Second); d != 100 {
		t.Fatalf("10s: got %d", d)
	}
	if d := maxRatingDelta(100 * time.Second); d != matchDeltaCap {
		t.Fatalf("100s should cap: got %d", d)
	}
}

func TestPickMatchPair_closeRatings(t *testing.T) {
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := t0.Add(30 * time.Second)
	a := db.LobbyEntry{PlayerID: "p1", Ready: true, SearchStartedAt: t0, Rating: 1500}
	b := db.LobbyEntry{PlayerID: "p2", Ready: true, SearchStartedAt: t0.Add(time.Second), Rating: 1520}
	gotA, gotB, ok := pickMatchPair([]db.LobbyEntry{a, b}, now)
	if !ok {
		t.Fatal("expected pair")
	}
	if gotA.PlayerID != "p1" || gotB.PlayerID != "p2" {
		t.Fatalf("want p1 vs p2 as first pair, got %s %s", gotA.PlayerID, gotB.PlayerID)
	}
}

func TestPickMatchPair_widensWithWait(t *testing.T) {
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := t0.Add(5 * time.Second) // maxDelta still 50 for first 10s
	strong := db.LobbyEntry{PlayerID: "s", Ready: true, SearchStartedAt: t0, Rating: 1800}
	weak := db.LobbyEntry{PlayerID: "w", Ready: true, SearchStartedAt: t0.Add(time.Second), Rating: 1500}
	_, _, ok := pickMatchPair([]db.LobbyEntry{strong, weak}, now)
	if ok {
		t.Fatal("300 rating diff should not match within 50 delta")
	}
	// 70s wait -> maxDelta 400 (50 + 7*50), |1800-1500| = 300 fits
	now = t0.Add(70 * time.Second)
	_, _, ok = pickMatchPair([]db.LobbyEntry{strong, weak}, now)
	if !ok {
		t.Fatal("after long wait, 300 gap should match within widened window")
	}
}

func TestPickMatchPair_tieBreakEarlierWait(t *testing.T) {
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := t0.Add(time.Hour)
	// A is longest waiter; B and C same rating distance from A; B waited longer than C
	a := db.LobbyEntry{PlayerID: "a", Ready: true, SearchStartedAt: t0, Rating: 1500}
	c := db.LobbyEntry{PlayerID: "c", Ready: true, SearchStartedAt: t0.Add(2 * time.Minute), Rating: 1520}
	b := db.LobbyEntry{PlayerID: "b", Ready: true, SearchStartedAt: t0.Add(time.Minute), Rating: 1520}
	gotA, gotB, ok := pickMatchPair([]db.LobbyEntry{a, b, c}, now)
	if !ok {
		t.Fatal("expected pair")
	}
	if gotA.PlayerID != "a" {
		t.Fatalf("A should be longest waiter, got %s", gotA.PlayerID)
	}
	if gotB.PlayerID != "b" {
		t.Fatalf("tie-break: should pick B (earlier search than C), got %s", gotB.PlayerID)
	}
}
