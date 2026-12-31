package poker

import (
	"cmp"
	"slices"

	"github.com/Mupk0/cardGames/internal/game/cards"
)

// Category is a kind of combination, from the weakest one.
type Category int

const (
	HighCard Category = iota
	Pair
	TwoPairs
	ThreeOfAKind
	Straight
	Flush
	FullHouse
	FourOfAKind
	StraightFlush // also the royal one, which is just the highest
)

var categoryNames = [...]string{
	"high_card", "pair", "two_pairs", "three_of_a_kind", "straight", "flush", "full_house", "four_of_a_kind", "straight_flush",
}

func (c Category) String() string { return categoryNames[c] }

var ranks = []string{"2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K", "A"}

var rankOrder = func() map[string]int {
	order := make(map[string]int, len(ranks))
	for i, rank := range ranks {
		order[rank] = i + 2
	}
	return order
}()

const handSize = 5

// Combination is what a hand is worth.
type Combination struct {
	Category Category
	// Cards are those that count, at most five, the most important first: the pair before the kickers
	Cards []string
	value int
}

// Compare returns a positive number if c is stronger than other, and 0 if they are equal. Suits do not matter.
func (c Combination) Compare(other Combination) int { return cmp.Compare(c.value, other.value) }

// Best returns the strongest combination of at most five of the cards. With fewer than five of them, as before the
// flop, there are no straights and flushes.
func Best(hand []string) Combination {
	if len(hand) <= handSize {
		return evaluate(hand)
	}
	var best Combination
	five := make([]string, 0, len(hand))
	var choose func(from int)
	choose = func(from int) {
		if len(five) == handSize {
			if c := evaluate(five); best.Cards == nil || c.Compare(best) > 0 {
				best = c
			}
			return
		}
		for i := from; i <= len(hand)-(handSize-len(five)); i++ {
			five = append(five, hand[i])
			choose(i + 1)
			five = five[:len(five)-1]
		}
	}
	choose(0)
	return best
}

func evaluate(hand []string) Combination {
	order := func(card string) int { return rankOrder[cards.Rank(card)] }
	var count [15]int // by the order of the rank; the bot evaluates many hands, and a map is slow
	different := 0
	flush := len(hand) == handSize
	for _, card := range hand {
		if count[order(card)]++; count[order(card)] == 1 {
			different++
		}
		flush = flush && cards.Suit(card) == cards.Suit(hand[0])
	}
	sorted := slices.SortedFunc(slices.Values(hand), func(x, y string) int {
		return cmp.Or(cmp.Compare(count[order(y)], count[order(x)]), cmp.Compare(order(y), order(x)), cmp.Compare(x, y))
	})
	straight := different == handSize && order(sorted[0])-order(sorted[4]) == 4
	if different == handSize && order(sorted[0]) == rankOrder["A"] && order(sorted[1]) == rankOrder["5"] {
		straight = true // from the ace to the five: the ace is the lowest card
		sorted = append(sorted[1:], sorted[0])
	}

	c := Combination{Cards: sorted}
	// How many cards of the first and of the second rank there are
	var first, second int
	if len(sorted) > 0 {
		first = count[order(sorted[0])]
	}
	if len(sorted) > first {
		second = count[order(sorted[first])]
	}
	switch {
	case straight && flush:
		c.Category = StraightFlush
	case first == 4:
		c.Category = FourOfAKind
	case first == 3 && second == 2:
		c.Category = FullHouse
	case flush:
		c.Category = Flush
	case straight:
		c.Category = Straight
	case first == 3:
		c.Category = ThreeOfAKind
	case first == 2 && second == 2:
		c.Category = TwoPairs
	case first == 2:
		c.Category = Pair
	}
	// The cards are compared in their order. An ace at the end of a straight is worth as much as in any other one, and
	// there it changes nothing
	c.value = int(c.Category)
	for i := range handSize {
		c.value *= 16
		if i < len(sorted) {
			c.value += order(sorted[i])
		}
	}
	return c
}
