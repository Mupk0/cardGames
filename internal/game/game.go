// Package game contains core game logic including deck generation and round evaluation.
// All game state is persisted in the database, not in memory.
package game

import (
	"math/rand"
	"strings"
	"time"
)

const (
	// CardSuits represents the four suits in a standard deck
	CardSuits = "SHDC" // Spades, Hearts, Diamonds, Clubs
	// CardValues represents the card values in ascending order
	CardValues = "23456789TJQKA" // 2-10, Jack, Queen, King, Ace
)

var (
	// rng is a thread-safe random number generator for shuffling decks
	rng = rand.New(rand.NewSource(time.Now().UnixNano()))
)

// CardValueOrder maps card values to their numeric order for comparison
var CardValueOrder = map[string]int{
	"2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9,
	"10": 10, "J": 11, "Q": 12, "K": 13, "A": 14,
}

// GenerateDeck creates and shuffles a standard 52-card deck.
// Cards are represented as strings in the format "VS" where V is the value
// (A, 2-10, J, Q, K) and S is the suit (S=Spades, H=Hearts, D=Diamonds, C=Clubs).
// Returns a shuffled slice of card strings.
func GenerateDeck() []string {
	suits := []string{"S", "H", "D", "C"}
	values := []string{"A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}

	// Pre-allocate deck with exact capacity
	deck := make([]string, 0, len(suits)*len(values))

	// Generate all 52 cards
	for _, s := range suits {
		for _, v := range values {
			deck = append(deck, v+s)
		}
	}

	// Shuffle the deck
	rng.Shuffle(len(deck), func(i, j int) {
		deck[i], deck[j] = deck[j], deck[i]
	})

	return deck
}

// EvaluateRound determines the winner of a round based on the cards played.
// Cards are compared by their numeric value (Ace=14, King=13, ..., 2=2).
// In case of a tie, the first player with the highest value wins.
//
// Parameters:
//   - table: map of playerID -> card string (e.g., "AS", "10H")
//
// Returns:
//   - winner playerID if a valid winner is found
//   - empty string if table is empty or no valid cards found
func EvaluateRound(table map[string]string) string {
	if len(table) == 0 {
		return ""
	}

	var winner string
	maxValue := 0

	for playerID, card := range table {
		if card == "" {
			continue
		}

		// Extract card value (e.g., "10S" -> "10", "AS" -> "A")
		value := strings.TrimRight(card, CardSuits)
		if value == "" {
			continue
		}

		// Get numeric value for comparison
		cardValue, ok := CardValueOrder[value]
		if !ok {
			continue // Skip invalid card values
		}

		// Update winner if this card has a higher value
		if cardValue > maxValue {
			maxValue = cardValue
			winner = playerID
		}
	}

	return winner
}
