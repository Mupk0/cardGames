package poker

import (
	"cmp"
	"math/bits"
	"slices"
	"strings"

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
	codes := encode(hand)
	v := strength(codes)
	c := Combination{Category: Category(v >> (4 * handSize)), value: v}
	c.Cards = counted(hand, codes, c)
	return c
}

// counted finds the cards that the value of the combination is about. Of equal ones the first in the hand count.
func counted(hand []string, codes []code, c Combination) []string {
	suit := -1 // any
	if c.Category == Flush || c.Category == StraightFlush {
		suit = flushSuit(codes)
	}
	found := make([]string, 0, handSize)
	for digit := handSize - 1; digit >= 0; {
		rank, first := c.rank(digit), len(found)
		if rank == 0 { // there are fewer than five cards
			break
		}
		same := 0
		for ; digit >= 0 && c.rank(digit) == rank; digit-- {
			same++
		}
		for i, card := range codes {
			if card.rank() == rank && (suit < 0 || card.suit() == suit) && len(found)-first < same {
				found = append(found, hand[i])
			}
		}
		slices.Sort(found[first:])
	}
	return found
}

// rank returns a digit of the value, see strength: 4 is the most important card, and 0 the least one.
func (c Combination) rank(digit int) int { return c.value >> (4 * digit) & 0xf }

func flushSuit(codes []code) int {
	var count [len(cards.Suits)]int
	for _, card := range codes {
		if count[card.suit()]++; count[card.suit()] == handSize {
			return card.suit()
		}
	}
	return -1
}

// code is a card as numbers, which are much quicker to compare: the order of the rank times 4, and the suit.
type code int

func (c code) rank() int { return int(c) / len(cards.Suits) }
func (c code) suit() int { return int(c) % len(cards.Suits) }

func encode(hand []string) []code {
	codes := make([]code, len(hand))
	for i, card := range hand {
		codes[i] = code(rankOrder[cards.Rank(card)]*len(cards.Suits) + strings.Index(cards.Suits, cards.Suit(card)))
	}
	return codes
}

// strength returns the value of the best combination of at most five of the cards, of which there may be up to 7: the
// category and then the ranks of the cards that count, the most important first, as digits of a hexadecimal number.
func strength(hand []code) int {
	var count [15]int
	var suits [len(cards.Suits)]uint // the ranks of every suit as bits
	var all uint
	for _, c := range hand {
		rank, suit := c.rank(), c.suit()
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
		rank := max(0, bits.Len(ranks)-1) // 0 if there are fewer than five cards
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
			v = v*16 + 14 // the ace
		} else {
			v = v*16 + rank
		}
	}
	return v
}
