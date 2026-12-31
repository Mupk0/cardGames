package poker

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Mupk0/cardGames/internal/game/cards"
)

// code is a card as numbers, which are much quicker to compare: the order of the rank times 4, and the suit.
type code int

func encode(hand []string) []code {
	codes := make([]code, len(hand))
	for i, card := range hand {
		codes[i] = code(rankOrder[cards.Rank(card)]*4 + strings.Index(cards.Suits, cards.Suit(card)))
	}
	return codes
}

// strength returns the same value as Best has for these cards, of which there must be from 5 to 7. It does not tell
// which of them count, but takes a hundredth of the time.
func strength(hand []code) int {
	var count [15]int
	var suits [4]uint // the ranks of every suit as bits
	var all uint
	for _, c := range hand {
		rank, suit := int(c)/4, int(c)%4
		count[rank]++
		suits[suit] |= 1 << rank
		all |= 1 << rank
	}
	flush := uint(0)
	for _, ranks := range suits {
		if bits.OnesCount(ranks) >= handSize {
			flush = ranks
		}
	}
	if top := straightTop(flush); top > 0 {
		return straightValue(StraightFlush, top)
	}

	var four, three, pair, second int
	for rank := 14; rank >= 2; rank-- {
		switch count[rank] {
		case 4:
			four = max(four, rank)
		case 3:
			if three == 0 {
				three = rank
			} else {
				pair = max(pair, rank) // two of the lower three cards
			}
		case 2:
			if pair == 0 {
				pair = rank
			} else if second == 0 {
				second = rank
			}
		}
	}
	if three > 0 && second > pair {
		pair = second
	}
	switch {
	case four > 0:
		return value(FourOfAKind, all, four, four, four, four)
	case three > 0 && pair > 0:
		return value(FullHouse, all, three, three, three, pair, pair)
	case flush > 0:
		return value(Flush, flush)
	}
	if top := straightTop(all); top > 0 {
		return straightValue(Straight, top)
	}
	switch {
	case three > 0:
		return value(ThreeOfAKind, all, three, three, three)
	case second > 0:
		return value(TwoPairs, all, pair, pair, second, second)
	case pair > 0:
		return value(Pair, all, pair, pair)
	default:
		return value(HighCard, all)
	}
}

// value puts together the category, the ranks of the combination, and the highest other ranks as the kickers.
func value(category Category, ranks uint, combination ...int) int {
	v, n := int(category), 0
	for _, rank := range combination {
		v, n = v*16+rank, n+1
		ranks &^= 1 << rank
	}
	for ; n < handSize; n++ {
		rank := bits.Len(ranks) - 1
		v = v*16 + rank
		ranks &^= 1 << rank
	}
	return v
}

// straightTop returns the highest rank of a straight among the ranks, or 0. An ace may also be the lowest card.
func straightTop(ranks uint) int {
	if ranks&(1<<14) != 0 {
		ranks |= 1 << 1
	}
	for top := 14; top >= 5; top-- {
		if run := uint(0b11111) << (top - 4); ranks&run == run {
			return top
		}
	}
	return 0
}

func straightValue(category Category, top int) int {
	v := int(category)
	for rank := top; rank > top-handSize; rank-- {
		if rank == 1 {
			v = v*16 + 14 // the ace, as in evaluate
		} else {
			v = v*16 + rank
		}
	}
	return v
}

// Equity estimates which part of the pot a hand wins on average against an unknown one, from 0 to 1, by dealing the
// other cards many times at random.
func Equity(hand, board []string, deals int) float64 {
	deck := encode(slices.DeleteFunc(cards.NewDeck(ranks...), func(card string) bool {
		return slices.Contains(hand, card) || slices.Contains(board, card)
	}))
	known := len(board)
	needed := holeCards + boardCards - known
	table := append(encode(board), make([]code, boardCards-known)...)
	mine, theirs := slices.Concat(encode(hand), table), slices.Concat(make([]code, holeCards), table)
	won := 0.0
	for range deals {
		for i := range needed {
			j := i + rand.IntN(len(deck)-i)
			deck[i], deck[j] = deck[j], deck[i]
		}
		copy(theirs, deck[:holeCards])
		copy(theirs[holeCards+known:], deck[holeCards:needed])
		copy(mine[holeCards+known:], deck[holeCards:needed])
		switch a, b := strength(mine), strength(theirs); {
		case a > b:
			won++
		case a == b:
			won += 0.5
		}
	}
	return won / float64(deals)
}
