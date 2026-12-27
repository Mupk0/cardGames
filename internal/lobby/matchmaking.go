package lobby

import (
	"sort"
	"time"

	"github.com/Mupk0/cardsGo/internal/db"
	"github.com/Mupk0/cardsGo/internal/games"
)

const (
	matchDelta0       = 50
	matchWidenEvery   = 10 * time.Second
	matchWidenStep    = 50
	matchAnyAfter     = time.Minute // then any opponent will do: better an uneven game than none
	matchAbsRatingCap = 1 << 30     // larger than any rating difference
)

// maxRatingDelta returns the rating difference allowed after the given wait.
func maxRatingDelta(wait time.Duration) int {
	if wait >= matchAnyAfter {
		return matchAbsRatingCap
	}
	return matchDelta0 + int(max(wait, 0)/matchWidenEvery)*matchWidenStep
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// pickMatchPair chooses two ready players who look for the same game: rating distance within an expanding window
// for the longest-waiting candidate A; tie-break on rating distance, then prefer B who
// has been waiting longer (earlier SearchStartedAt). In a game without a rating only the waiting time counts.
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
			B := byWait[j]
			if i == j || A.Kind != B.Kind {
				continue
			}
			rd := 0
			if games.Rated(A.Kind) {
				rd = absInt(A.Rating - B.Rating)
			}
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
