package poker

import (
	"math/rand/v2"
	"slices"

	"github.com/Mupk0/cardGames/internal/game/cards"
)

// Equity returns which part of the pot a hand wins on average against an unknown one, from 0 to 1. While there are cards
// to open, it is an estimate: they are dealt that many times at random. With the whole board every hand of the opponent
// is compared instead: there are only 990 of them.
func Equity(hand, board []string, deals int) float64 {
	known := len(board)
	table := append(encode(board), make([]code, boardCards-known)...)
	mine, theirs := slices.Concat(encode(hand), table), slices.Concat(make([]code, holeCards), table)
	deck := unseen(mine)
	if known == boardCards {
		return exactEquity(strength(mine), theirs, deck)
	}
	needed := holeCards + boardCards - known
	won := 0.0
	for range deals {
		for i := range needed {
			j := i + rand.IntN(len(deck)-i)
			deck[i], deck[j] = deck[j], deck[i]
		}
		copy(theirs, deck[:holeCards])
		copy(theirs[holeCards+known:], deck[holeCards:needed])
		copy(mine[holeCards+known:], deck[holeCards:needed])
		won += share(strength(mine), strength(theirs))
	}
	return won / float64(deals)
}

// exactEquity goes through all the pairs of cards that the opponent may have. The board is in theirs already.
func exactEquity(mine int, theirs, deck []code) float64 {
	won, hands := 0.0, 0
	for i, first := range deck {
		for _, second := range deck[i+1:] {
			theirs[0], theirs[1] = first, second
			won += share(mine, strength(theirs))
			hands++
		}
	}
	return won / float64(hands)
}

// share returns which part of the pot the first of two hands gets.
func share(mine, theirs int) float64 {
	switch {
	case mine > theirs:
		return 1
	case mine == theirs:
		return 0.5
	default:
		return 0
	}
}

// unseen returns the rest of the deck, in order.
func unseen(known []code) []code {
	deck := make([]code, 0, len(ranks)*len(cards.Suits))
	for _, rank := range ranks {
		for suit := range len(cards.Suits) {
			if c := code(rankOrder[rank]*len(cards.Suits) + suit); !slices.Contains(known, c) {
				deck = append(deck, c)
			}
		}
	}
	return deck
}
