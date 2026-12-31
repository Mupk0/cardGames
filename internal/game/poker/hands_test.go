package poker

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/cards"
)

func TestBest(t *testing.T) {
	for _, tt := range []struct {
		hand     string
		category Category
		cards    string
	}{
		{"", HighCard, ""},
		{"KH AH", HighCard, "AH KH"},
		{"7H 7S", Pair, "7H 7S"},
		{"AH KH KD 9C 4H", Pair, "KD KH AH 9C 4H"},
		{"AH KH KD 9C 4H 7S 2D", Pair, "KD KH AH 9C 7S"},
		{"AH QD JC 9C 8H 7S 2D", HighCard, "AH QD JC 9C 8H"},
		{"3H 3D 9C 9H KS KD 2D", TwoPairs, "KD KS 9C 9H 3H"},
		{"3H 3D 3C 9H KS QD 2D", ThreeOfAKind, "3C 3D 3H KS QD"},
		{"10H JD QC KH AS 2D 3D", Straight, "AS KH QC JD 10H"},
		{"AH 2D 3C 4H 5S KD KC", Straight, "5S 4H 3C 2D AH"},
		{"AH 2D 3C 4H 5S 6D KC", Straight, "6D 5S 4H 3C 2D"},
		{"QH KD AC 2H 3S 4D 9C", HighCard, "AC KD QH 9C 4D"}, // an ace does not join the ends
		{"2H 9H KH 4H 5H 6D 7C", Flush, "KH 9H 5H 4H 2H"},
		{"2H 9H KH 4H 5H AH 7C", Flush, "AH KH 9H 5H 4H"},
		{"2H 9H KH 4H 5D 6D 7C", HighCard, "KH 9H 7C 6D 5D"},
		{"3H 3D 3C 9H 9S 9D 2D", FullHouse, "9D 9H 9S 3D 3H"},
		{"3H 3D 9C 9H 9S KD KC", FullHouse, "9C 9H 9S KC KD"},
		{"3H 3D 3C 3S 9S 9D KD", FourOfAKind, "3C 3D 3H 3S KD"},
		{"5C 6C 7C 8C 9C 10D AC", StraightFlush, "9C 8C 7C 6C 5C"},
		{"AC 2C 3C 4C 5C KC 9D", StraightFlush, "5C 4C 3C 2C AC"},
		{"10S JS QS KS AS 9S 9D", StraightFlush, "AS KS QS JS 10S"},
	} {
		hand := strings.Fields(tt.hand)
		if got := Best(hand); got.Category != tt.category || strings.Join(got.Cards, " ") != tt.cards {
			t.Errorf("%s: %s %v, want %s %s", tt.hand, got.Category, got.Cards, tt.category, tt.cards)
		}
		if strings.Join(hand, " ") != tt.hand {
			t.Errorf("%s was changed to %v", tt.hand, hand)
		}
	}
}

func TestCompare(t *testing.T) {
	// From the strongest one
	hands := []string{
		"10S JS QS KS AS", "5C 6C 7C 8C 9C", "AC 2C 3C 4C 5C", "3H 3D 3C 3S KD", "2H 2D 2C 2S AD", "9C 9H 9S 2C 2D", "3H 3D 3C AS AD",
		"AH KH 9H 5H 4H", "AD KD 9D 5D 3D", "10H JD QC KH AS", "2D 3C 4H 5S 6D", "AH 2D 3C 4H 5S", "3H 3D 3C KS QD", "3H 3D 3C KS JD",
		"KS KD 3H 3D 2D", "QS QD JH JD AD", "KH KD AH 9C 7S", "KH KD QH JC 10S", "AH QD JC 9C 8H", "KH QD JC 9C 8H",
	}
	for i, x := range hands {
		for j, y := range hands {
			got := Best(strings.Fields(x)).Compare(Best(strings.Fields(y)))
			if want := j - i; (got > 0) != (want > 0) || (got < 0) != (want < 0) {
				t.Errorf("%s and %s: %d", x, y, got)
			}
		}
	}
	if Best(strings.Fields("AH KH 9D 5C 4S")).Compare(Best(strings.Fields("AS KD 9C 5H 4D"))) != 0 {
		t.Error("the suits matter")
	}
	// Both play the board
	board := strings.Fields("10H JD QC KH AS")
	if Best(append(slices.Clone(board), "2D", "3D")).Compare(Best(append(slices.Clone(board), "AH", "AD"))) != 0 {
		t.Error("cards outside the best five matter")
	}
}

// The numbers of the combinations of five cards are well known.
func TestAllHands(t *testing.T) {
	t.Parallel() // it is long
	var deck []string
	for _, rank := range ranks {
		for _, suit := range "SHDC" {
			deck = append(deck, rank+string(suit))
		}
	}
	if testing.Short() {
		t.Skip("2.6 million hands")
	}
	var got [StraightFlush + 1]int
	codes, hand := encode(deck), make([]code, handSize)
	n := len(deck)
	for a := range n {
		for b := a + 1; b < n; b++ {
			for c := b + 1; c < n; c++ {
				for d := c + 1; d < n; d++ {
					for e := d + 1; e < n; e++ {
						hand[0], hand[1], hand[2], hand[3], hand[4] = codes[a], codes[b], codes[c], codes[d], codes[e]
						got[strength(hand)>>(4*handSize)]++
					}
				}
			}
		}
	}
	want := map[Category]int{
		HighCard: 1302540, Pair: 1098240, TwoPairs: 123552, ThreeOfAKind: 54912, Straight: 10200, Flush: 5108,
		FullHouse: 3744, FourOfAKind: 624, StraightFlush: 40,
	}
	for category, number := range want {
		if got[category] != number {
			t.Errorf("%s: %d hands, want %d", category, got[category], number)
		}
	}
}

// Best must agree with a simple evaluation, also about which of equal cards count.
func TestBestAgreesWithTheRules(t *testing.T) {
	seen := map[Category]bool{}
	for i := range 80000 {
		deck := cards.NewDeck(ranks...)
		if i%2 == 0 { // straight flushes and the like are rare in the whole deck
			deck = cards.NewDeck("2", "3", "4", "5", "A")
		}
		hand := deck[:i/2%8]
		got, want := Best(hand), slowBest(hand)
		seen[want.Category] = true
		if got.Category != want.Category || got.value != want.value || !slices.Equal(got.Cards, want.Cards) {
			t.Fatalf("%v: %s %v %x, want %s %v %x", hand, got.Category, got.Cards, got.value, want.Category, want.Cards, want.value)
		}
	}
	if len(seen) != len(categoryNames) {
		t.Errorf("only %v were compared", seen)
	}
}

// slowBest compares all the combinations of five cards, literally by the rules.
func slowBest(hand []string) Combination {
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
	var count [15]int // by the order of the rank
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
