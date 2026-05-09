// Package rating implements Elo rating updates for 1v1 matches.
package rating

import "math"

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

// DeltasAfterMatch returns integer rating changes for winner and loser (winner first, loser second).
func DeltasAfterMatch(ratingWinner, ratingLoser int, gamesWinnerBefore, gamesLoserBefore int) (deltaWinner, deltaLoser int) {
	rw := float64(ratingWinner)
	rl := float64(ratingLoser)
	ew := ExpectedScore(rw, rl) // expected for winner vs loser
	el := 1.0 - ew

	kw := float64(KForPlayer(gamesWinnerBefore))
	kl := float64(KForPlayer(gamesLoserBefore))

	dw := kw * (1.0 - ew)
	dl := kl * (0.0 - el)

	return int(math.Round(dw)), int(math.Round(dl))
}
