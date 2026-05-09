package lobby

import (
	"sort"
	"time"

	"github.com/example/cardgame-backend/internal/db"
)

const (
	matchDelta0       = 50
	matchWidenEvery   = 10 * time.Second
	matchWidenStep    = 50
	matchDeltaCap     = 400
	matchAbsRatingCap = 1 << 30 // abs rating diff guard for int overflow on subtraction
)

func maxRatingDelta(wait time.Duration) int {
	if wait < 0 {
		wait = 0
	}
	steps := int(wait / matchWidenEvery)
	d := matchDelta0 + steps*matchWidenStep
	if d > matchDeltaCap {
		return matchDeltaCap
	}
	return d
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// pickMatchPair chooses two ready players: rating distance within an expanding window
// for the longest-waiting candidate A; tie-break on rating distance, then prefer B who
// has been waiting longer (earlier SearchStartedAt).
func pickMatchPair(ready []db.LobbyEntry, now time.Time) (a, b db.LobbyEntry, ok bool) {
	if len(ready) < 2 {
		return db.LobbyEntry{}, db.LobbyEntry{}, false
	}
	byWait := make([]db.LobbyEntry, len(ready))
	copy(byWait, ready)
	sort.Slice(byWait, func(i, j int) bool {
		return byWait[i].SearchStartedAt.Before(byWait[j].SearchStartedAt)
	})

	for i := range byWait {
		A := byWait[i]
		waitA := now.Sub(A.SearchStartedAt)
		delta := maxRatingDelta(waitA)

		bestJ := -1
		bestDiff := matchAbsRatingCap
		var bestBStart time.Time

		for j := range byWait {
			if i == j {
				continue
			}
			B := byWait[j]
			rd := absInt(A.Rating - B.Rating)
			if rd > delta {
				continue
			}
			if bestJ < 0 || rd < bestDiff || (rd == bestDiff && B.SearchStartedAt.Before(bestBStart)) {
				bestJ = j
				bestDiff = rd
				bestBStart = B.SearchStartedAt
			}
		}
		if bestJ >= 0 {
			return A, byWait[bestJ], true
		}
	}
	return db.LobbyEntry{}, db.LobbyEntry{}, false
}
