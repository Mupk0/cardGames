package poker

import (
	"slices"
	"strings"
	"testing"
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
	hand := make([]string, handSize)
	n := len(deck)
	for a := range n {
		for b := a + 1; b < n; b++ {
			for c := b + 1; c < n; c++ {
				for d := c + 1; d < n; d++ {
					for e := d + 1; e < n; e++ {
						hand[0], hand[1], hand[2], hand[3], hand[4] = deck[a], deck[b], deck[c], deck[d], deck[e]
						got[evaluate(hand).Category]++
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
