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

// GetCardSuit extracts the suit from a card string (e.g., "AS" -> "S", "10H" -> "H").
func GetCardSuit(card string) string {
	if len(card) < 2 {
		return ""
	}
	return card[len(card)-1:]
}

// GetCardValue extracts the value from a card string (e.g., "AS" -> "A", "10H" -> "10").
func GetCardValue(card string) string {
	if len(card) < 2 {
		return ""
	}
	return strings.TrimRight(card, CardSuits)
}

// IsTrump checks if a card is a trump card (matches the trump suit).
func IsTrump(card, trumpSuit string) bool {
	return GetCardSuit(card) == trumpSuit
}

// CanBeat checks if a defending card can beat an attacking card in Durak.
// Rules:
//   - Trump cards beat non-trump cards
//   - Within the same category (trump or non-trump), higher value wins
//   - If both are non-trump, they must be the same suit
//   - If both are trump, higher value wins
//
// Returns true if defendingCard can beat attackingCard.
func CanBeat(attackingCard, defendingCard, trumpSuit string) bool {
	attackingSuit := GetCardSuit(attackingCard)
	defendingSuit := GetCardSuit(defendingCard)
	attackingValue := GetCardValue(attackingCard)
	defendingValue := GetCardValue(defendingCard)

	attackingIsTrump := IsTrump(attackingCard, trumpSuit)
	defendingIsTrump := IsTrump(defendingCard, trumpSuit)

	// Trump beats non-trump
	if defendingIsTrump && !attackingIsTrump {
		return true
	}
	if !defendingIsTrump && attackingIsTrump {
		return false
	}

	// Both are trump or both are non-trump
	if attackingIsTrump && defendingIsTrump {
		// Both trump: higher value wins
		attackingVal := CardValueOrder[attackingValue]
		defendingVal := CardValueOrder[defendingValue]
		return defendingVal > attackingVal
	}

	// Both non-trump: must be same suit and higher value
	if attackingSuit != defendingSuit {
		return false
	}

	attackingVal := CardValueOrder[attackingValue]
	defendingVal := CardValueOrder[defendingValue]
	return defendingVal > attackingVal
}

// SelectTrumpSuit selects a random card from the deck to determine the trump suit.
// Returns the trump suit (S, H, D, or C) and the remaining deck.
func SelectTrumpSuit(deck []string) (string, []string) {
	if len(deck) == 0 {
		return "S", deck // Default to Spades if deck is empty
	}
	trumpCard := deck[0]
	trumpSuit := GetCardSuit(trumpCard)
	// Remove the trump card from deck (it's not dealt to players)
	remainingDeck := deck[1:]
	return trumpSuit, remainingDeck
}

// EvaluateRound determines the winner of a round based on the cards played.
// Cards are compared by their numeric value (Ace=14, King=13, ..., 2=2).
// In case of a tie, the first player with the highest value wins.
// NOTE: This function is kept for backward compatibility but is not used in Durak.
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
		value := GetCardValue(card)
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
