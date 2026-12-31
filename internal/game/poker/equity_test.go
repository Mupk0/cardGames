package poker

import (
	"math"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/cards"
)

func TestEquity(t *testing.T) {
	for _, tt := range []struct {
		hand, board string
		want        float64
	}{
		{"AS AH", "", 0.85}, // well known numbers
		{"7S 2H", "", 0.35},
		{"KS QS", "", 0.63},
		{"2S 3D", "10H JH QH KH AH", 0.5}, // both play the board
		{"AS KS", "10S JS QS", 1},
	} {
		if got := Equity(strings.Fields(tt.hand), strings.Fields(tt.board), 4000); math.Abs(got-tt.want) > 0.04 {
			t.Errorf("%s with %q wins %.3f, want %.2f", tt.hand, tt.board, got, tt.want)
		}
	}
}

// The quick evaluation must agree with the one that the rules use.
func TestStrength(t *testing.T) {
	seen := map[Category]bool{}
	for i := range 60000 {
		deck := cards.NewDeck(ranks...)
		if i%2 == 0 { // straight flushes and the like are rare in the whole deck
			deck = cards.NewDeck("2", "3", "4", "5", "A")
		}
		hand := deck[:5+i%3]
		best := Best(hand)
		seen[best.Category] = true
		if got := strength(encode(hand)); got != best.value {
			t.Fatalf("%v: %x, want %s %x", hand, got, best.Category, best.value)
		}
	}
	if len(seen) != len(categoryNames) {
		t.Errorf("only %v were compared", seen)
	}
}
