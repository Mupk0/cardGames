package lobby

import (
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/db"
	"github.com/Mupk0/cardGames/internal/games"
)

func TestMaxRatingDelta(t *testing.T) {
	if d := maxRatingDelta(0); d != 50 {
		t.Fatalf("zero wait: got %d", d)
	}
	if d := maxRatingDelta(10 * time.Second); d != 100 {
		t.Fatalf("10s: got %d", d)
	}
	if d := maxRatingDelta(59 * time.Second); d != 300 {
		t.Fatalf("59s: got %d", d)
	}
	if d := maxRatingDelta(time.Minute); d != matchAbsRatingCap {
		t.Fatalf("any opponent should do after a minute: got %d", d)
	}
}

func TestPickMatchPair_closeRatings(t *testing.T) {
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := t0.Add(30 * time.Second)
	a := db.LobbyEntry{PlayerID: "p1", Ready: true, Kind: games.Durak, SearchStartedAt: t0, Rating: 1500}
	b := db.LobbyEntry{PlayerID: "p2", Ready: true, Kind: games.Durak, SearchStartedAt: t0.Add(time.Second), Rating: 1520}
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
	strong := db.LobbyEntry{PlayerID: "s", Ready: true, Kind: games.Durak, SearchStartedAt: t0, Rating: 1800}
	weak := db.LobbyEntry{PlayerID: "w", Ready: true, Kind: games.Durak, SearchStartedAt: t0.Add(time.Second), Rating: 1500}
	_, _, ok := pickMatchPair([]db.LobbyEntry{strong, weak}, now)
	if ok {
		t.Fatal("300 rating diff should not match within 50 delta")
	}
	// 50s wait -> maxDelta 300 (50 + 5*50), |1800-1500| = 300 fits
	now = t0.Add(50 * time.Second)
	_, _, ok = pickMatchPair([]db.LobbyEntry{strong, weak}, now)
	if !ok {
		t.Fatal("after long wait, 300 gap should match within widened window")
	}
}

func TestPickMatchPair_anyOpponentAfterMinute(t *testing.T) {
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	strong := db.LobbyEntry{PlayerID: "s", Ready: true, Kind: games.Durak, SearchStartedAt: t0, Rating: 2600}
	weak := db.LobbyEntry{PlayerID: "w", Ready: true, Kind: games.Durak, SearchStartedAt: t0.Add(55 * time.Second), Rating: 1200}
	closer := db.LobbyEntry{PlayerID: "c", Ready: true, Kind: games.Durak, SearchStartedAt: t0.Add(58 * time.Second), Rating: 1700}
	entries := []db.LobbyEntry{strong, weak, closer}
	if _, _, ok := pickMatchPair(entries, t0.Add(59*time.Second)); ok {
		t.Fatal("matched too far ratings before a minute has passed")
	}
	a, b, ok := pickMatchPair(entries, t0.Add(time.Minute))
	if !ok || a.PlayerID != "s" || b.PlayerID != "c" {
		t.Fatalf("want s vs c, the closest rating; got %q vs %q, ok=%v", a.PlayerID, b.PlayerID, ok)
	}
}

func TestPickMatchPair_tieBreakEarlierWait(t *testing.T) {
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	now := t0.Add(time.Hour)
	// A is longest waiter; B and C same rating distance from A; B waited longer than C
	a := db.LobbyEntry{PlayerID: "a", Ready: true, Kind: games.Durak, SearchStartedAt: t0, Rating: 1500}
	c := db.LobbyEntry{PlayerID: "c", Ready: true, Kind: games.Durak, SearchStartedAt: t0.Add(2 * time.Minute), Rating: 1520}
	b := db.LobbyEntry{PlayerID: "b", Ready: true, Kind: games.Durak, SearchStartedAt: t0.Add(time.Minute), Rating: 1520}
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
