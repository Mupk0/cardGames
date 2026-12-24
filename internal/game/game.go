// Package game contains core game logic including deck generation and round evaluation.
// All game state is persisted in the database, not in memory.
package game

import (
	crand "crypto/rand"
	"encoding/binary"
	"math/rand/v2"
	"strings"
)

const (
	// CardSuits represents the four suits in a standard deck
	CardSuits = "SHDC" // Spades, Hearts, Diamonds, Clubs
)

// cryptoSource is a rand.Source backed by the operating system's secure generator, so the order of a
// deck cannot be predicted from earlier games. It has no state and is safe for concurrent use.
type cryptoSource struct{}

func (cryptoSource) Uint64() uint64 {
	var b [8]byte
	_, _ = crand.Read(b[:]) // never returns an error since Go 1.24
	return binary.NativeEndian.Uint64(b[:])
}

// rng shuffles decks.
var rng = rand.New(cryptoSource{})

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
//   - Equal values cannot beat (defending card must be strictly higher)
//
// Returns true if defendingCard can beat attackingCard.
// Returns false if cards are invalid or cannot be compared.
func CanBeat(attackingCard, defendingCard, trumpSuit string) bool {
	// Validate that we can extract suit and value from both cards
	attackingSuit := GetCardSuit(attackingCard)
	defendingSuit := GetCardSuit(defendingCard)
	attackingValue := GetCardValue(attackingCard)
	defendingValue := GetCardValue(defendingCard)

	// If we can't extract valid suit or value, return false
	if attackingSuit == "" || defendingSuit == "" || attackingValue == "" || defendingValue == "" {
		return false
	}

	// Validate that card values exist in CardValueOrder
	attackingVal, attackingValOk := CardValueOrder[attackingValue]
	defendingVal, defendingValOk := CardValueOrder[defendingValue]
	if !attackingValOk || !defendingValOk {
		return false
	}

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
		// Both trump: higher value wins (strictly greater)
		return defendingVal > attackingVal
	}

	// Both non-trump: must be same suit and higher value
	if attackingSuit != defendingSuit {
		return false
	}

	// Same suit, non-trump: defending card must have strictly higher value
	return defendingVal > attackingVal
}

// SelectTrumpCard selects the last card from the deck as the trump card.
// The trump card remains visible on the board (not removed from deck).
// Returns the trump card and the deck (unchanged).
// The trump suit can be derived from the trump card using GetCardSuit.
func SelectTrumpCard(deck []string) (string, []string) {
	if len(deck) == 0 {
		return "", deck // Empty deck, no trump card
	}
	// Use the last card in the deck as the trump card
	trumpCard := deck[len(deck)-1]
	// Keep the trump card in the deck (it will be visible on the board)
	return trumpCard, deck
}
