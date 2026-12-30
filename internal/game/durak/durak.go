// Package durak has the rules of Durak. It knows nothing about the database and network.
package durak

import (
	"fmt"

	"github.com/Mupk0/cardGames/internal/game/cards"
)

// RankOrder maps card values to their numeric order for comparison
var RankOrder = map[string]int{
	"2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9,
	"10": 10, "J": 11, "Q": 12, "K": 13, "A": 14,
}

// New deals a game: 36 cards, six for each player. The last card of the deck shows the trump suit, and the
// player with the lowest trump attacks first.
func New(playerIDs []string) (*State, error) {
	if len(playerIDs) != 2 {
		return nil, fmt.Errorf("durak: %d players, want 2", len(playerIDs))
	}
	deck := cards.NewDeck("6", "7", "8", "9", "10", "J", "Q", "K", "A")
	st := &State{Phase: PhaseAttack, TrumpCard: deck[len(deck)-1], Deck: deck}
	for _, id := range playerIDs {
		st.Players = append(st.Players, Player{ID: id})
	}
	st.deal(playerIDs[0])
	st.AttackerID, st.DefenderID = playerIDs[0], playerIDs[1]
	if firstAttacker(st.Players, st.TrumpCard) == playerIDs[1] {
		st.AttackerID, st.DefenderID = playerIDs[1], playerIDs[0]
	}
	return st, nil
}

// IsTrump checks if a card is a trump card (matches the trump suit).
func IsTrump(card, trumpSuit string) bool {
	return cards.Suit(card) == trumpSuit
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
	attackingSuit := cards.Suit(attackingCard)
	defendingSuit := cards.Suit(defendingCard)
	attackingValue := cards.Rank(attackingCard)
	defendingValue := cards.Rank(defendingCard)

	// If we can't extract valid suit or value, return false
	if attackingSuit == "" || defendingSuit == "" || attackingValue == "" || defendingValue == "" {
		return false
	}

	// Validate that card values exist in RankOrder
	attackingVal, attackingValOk := RankOrder[attackingValue]
	defendingVal, defendingValOk := RankOrder[defendingValue]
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
