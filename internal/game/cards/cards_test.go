package cards

import (
	"slices"
	"testing"
)

func TestNewDeck(t *testing.T) {
	deck := NewDeck("9", "10", "A")
	slices.Sort(deck)
	want := []string{"10C", "10D", "10H", "10S", "9C", "9D", "9H", "9S", "AC", "AD", "AH", "AS"}
	if !slices.Equal(deck, want) {
		t.Errorf("deck = %v, want %v", deck, want)
	}
	if a, b := NewDeck("2", "3", "4", "5", "6", "7", "8", "9"), NewDeck("2", "3", "4", "5", "6", "7", "8", "9"); slices.Equal(a, b) {
		t.Error("two decks have the same order")
	}
}

func TestSuitAndRank(t *testing.T) {
	for _, tt := range []struct{ card, suit, rank string }{
		{"AS", "S", "A"}, {"10H", "H", "10"}, {"KD", "D", "K"}, {"", "", ""}, {"A", "", ""},
	} {
		if suit, rank := Suit(tt.card), Rank(tt.card); suit != tt.suit || rank != tt.rank {
			t.Errorf("%q: suit %q, rank %q, want %q and %q", tt.card, suit, rank, tt.suit, tt.rank)
		}
	}
}
