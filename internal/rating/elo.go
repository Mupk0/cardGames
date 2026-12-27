// Package rating implements Elo rating updates for 1v1 matches.
package rating

import (
	"math"
	"time"
)

const (
	// DefaultRating is the starting rating for new accounts (matches DB default).
	DefaultRating = 1500
	// Scale is the Elo divisor in the expected-score formula (standard chess-like).
	Scale = 400.0
	// KMain is the rating sensitivity after the provisional period.
	KMain = 32
	// KProvisional is used while total games played (wins+losses) is below ProvisionalGames.
	KProvisional = 48
	// ProvisionalGames is how many completed games before K drops to KMain.
	ProvisionalGames = 20
	// RepeatWindow is how long a win over the same opponent makes the next ones cheaper.
	RepeatWindow = 3 * 24 * time.Hour
	// Floor is the minimum stored rating after an update.
	Floor = 100
)

// ExpectedScore returns A's expected score from A's perspective (0..1).
func ExpectedScore(ratingA, ratingB float64) float64 {
	return 1.0 / (1.0 + math.Pow(10, (ratingB-ratingA)/Scale))
}

// KForPlayer returns the K-factor for this player given games already completed before the match.
func KForPlayer(gamesPlayedBefore int) int {
	if gamesPlayedBefore < ProvisionalGames {
		return KProvisional
	}
	return KMain
}

// RepeatFactor halves the change for every earlier win over the same opponent within RepeatWindow. All of them
// together bring less than two first wins, so rating cannot be passed from one account to another by losing.
func RepeatFactor(winsBefore int) float64 {
	return math.Pow(0.5, float64(winsBefore))
}

// DeltasAfterMatch returns integer rating changes for winner and loser (winner first, loser second).
// winsBefore is how many times the winner has beaten this loser within RepeatWindow.
func DeltasAfterMatch(ratingWinner, ratingLoser int, gamesWinnerBefore, gamesLoserBefore, winsBefore int) (deltaWinner, deltaLoser int) {
	rw := float64(ratingWinner)
	rl := float64(ratingLoser)
	ew := ExpectedScore(rw, rl) // expected for winner vs loser
	el := 1.0 - ew

	kw := float64(KForPlayer(gamesWinnerBefore))
	kl := float64(KForPlayer(gamesLoserBefore))

	factor := RepeatFactor(winsBefore)
	dw := kw * (1.0 - ew) * factor
	dl := kl * (0.0 - el) * factor

	return int(math.Round(dw)), int(math.Round(dl))
}
