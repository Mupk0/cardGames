package poker

import (
	"math"
	"slices"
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

// With the whole board nothing is random.
func TestEquityOnTheRiver(t *testing.T) {
	hand, board := strings.Fields("AH KD"), strings.Fields("KH 9C 4H 7S 2D")
	want, hands := 0.0, 0
	mine := Best(append(strings.Fields("AH KD"), board...))
	deck := slices.DeleteFunc(cards.NewDeck(ranks...), func(card string) bool {
		return slices.Contains(hand, card) || slices.Contains(board, card)
	})
	for i, first := range deck {
		for _, second := range deck[i+1:] {
			switch result := mine.Compare(Best(append([]string{first, second}, board...))); {
			case result > 0:
				want++
			case result == 0:
				want += 0.5
			}
			hands++
		}
	}
	want /= float64(hands)
	if got := Equity(hand, board, 1); hands != 990 || math.Abs(got-want) > 1e-9 {
		t.Errorf("wins %.4f, want %.4f of %d hands", got, want, hands)
	}
}
