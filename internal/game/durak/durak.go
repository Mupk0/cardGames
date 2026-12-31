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

// CanBeat reports whether a defending card beats an attacking one: a higher card of the same suit does, and a trump
// beats every other suit. A string that is not a card neither beats nor can be beaten.
func CanBeat(attackingCard, defendingCard, trumpSuit string) bool {
	attacking, attackingOk := RankOrder[cards.Rank(attackingCard)]
	defending, defendingOk := RankOrder[cards.Rank(defendingCard)]
	if !attackingOk || !defendingOk {
		return false
	}
	if cards.Suit(attackingCard) == cards.Suit(defendingCard) {
		return defending > attacking
	}
	return IsTrump(defendingCard, trumpSuit)
}
