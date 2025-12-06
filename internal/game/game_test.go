package game

import "testing"

func TestCanBeat(t *testing.T) {
	tests := []struct {
		name           string
		attackingCard  string
		defendingCard  string
		trumpSuit      string
		expectedResult bool
		description    string
	}{
		// Trump beats non-trump
		{
			name:           "Trump beats non-trump",
			attackingCard:  "AH", // Hearts (non-trump)
			defendingCard:  "2S", // Spades (trump)
			trumpSuit:      "S",
			expectedResult: true,
			description:    "Any trump card beats any non-trump card",
		},
		{
			name:           "Non-trump cannot beat trump",
			attackingCard:  "AS", // Spades (trump)
			defendingCard:  "KH", // Hearts (non-trump)
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Non-trump cannot beat trump, even with higher value",
		},
		// Both trump: higher value wins
		{
			name:           "Higher trump beats lower trump",
			attackingCard:  "2S", // Spades (trump)
			defendingCard:  "AS", // Spades (trump), higher value
			trumpSuit:      "S",
			expectedResult: true,
			description:    "Higher trump value beats lower trump value",
		},
		{
			name:           "Lower trump cannot beat higher trump",
			attackingCard:  "AS", // Spades (trump)
			defendingCard:  "2S", // Spades (trump), lower value
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Lower trump value cannot beat higher trump value",
		},
		{
			name:           "Equal trump values cannot beat",
			attackingCard:  "KS", // Spades (trump)
			defendingCard:  "KS", // Spades (trump), same value
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Equal values cannot beat (must be strictly higher)",
		},
		// Both non-trump: same suit and higher value
		{
			name:           "Same suit, higher value beats",
			attackingCard:  "2H", // Hearts (non-trump)
			defendingCard:  "AH", // Hearts (non-trump), higher value
			trumpSuit:      "S",
			expectedResult: true,
			description:    "Same suit, higher value beats",
		},
		{
			name:           "Same suit, lower value cannot beat",
			attackingCard:  "AH", // Hearts (non-trump)
			defendingCard:  "2H", // Hearts (non-trump), lower value
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Same suit, lower value cannot beat",
		},
		{
			name:           "Different suit, non-trump cannot beat",
			attackingCard:  "2H", // Hearts (non-trump)
			defendingCard:  "AD", // Diamonds (non-trump), different suit
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Different suit, non-trump cannot beat even with higher value",
		},
		{
			name:           "Same suit, equal value cannot beat",
			attackingCard:  "KH", // Hearts (non-trump)
			defendingCard:  "KH", // Hearts (non-trump), same value
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Equal values cannot beat (must be strictly higher)",
		},
		// Edge cases
		{
			name:           "Invalid attacking card",
			attackingCard:  "XX", // Invalid card
			defendingCard:  "AS",
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Invalid card should return false",
		},
		{
			name:           "Invalid defending card",
			attackingCard:  "AS",
			defendingCard:  "XX", // Invalid card
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Invalid card should return false",
		},
		{
			name:           "Empty attacking card",
			attackingCard:  "",
			defendingCard:  "AS",
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Empty card should return false",
		},
		{
			name:           "Empty defending card",
			attackingCard:  "AS",
			defendingCard:  "",
			trumpSuit:      "S",
			expectedResult: false,
			description:    "Empty card should return false",
		},
		// Real game scenarios
		{
			name:           "10 beats 9 same suit",
			attackingCard:  "9C",
			defendingCard:  "10C",
			trumpSuit:      "S",
			expectedResult: true,
			description:    "10 should beat 9 in same suit",
		},
		{
			name:           "Ace beats King same suit",
			attackingCard:  "KC",
			defendingCard:  "AC",
			trumpSuit:      "S",
			expectedResult: true,
			description:    "Ace should beat King in same suit",
		},
		{
			name:           "Jack beats 10 same suit",
			attackingCard:  "10C",
			defendingCard:  "JC",
			trumpSuit:      "S",
			expectedResult: true,
			description:    "Jack should beat 10 in same suit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CanBeat(tt.attackingCard, tt.defendingCard, tt.trumpSuit)
			if result != tt.expectedResult {
				t.Errorf("CanBeat(%q, %q, %q) = %v, want %v. %s",
					tt.attackingCard, tt.defendingCard, tt.trumpSuit,
					result, tt.expectedResult, tt.description)
			}
		})
	}
}

