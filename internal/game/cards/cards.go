// Package cards has what all card games share. Which card is higher is a matter of each game.
//
// A card is a string: the rank (2-10, J, Q, K, A) and the suit (S, H, D, C), for example "10H".
package cards

import (
	crand "crypto/rand"
	"encoding/binary"
	"math/rand/v2"
	"strings"
)

// Suits are Spades, Hearts, Diamonds and Clubs.
const Suits = "SHDC"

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

// NewDeck returns a shuffled deck with a card of every suit for each of the ranks.
func NewDeck(ranks ...string) []string {
	deck := make([]string, 0, len(Suits)*len(ranks))
	for _, suit := range Suits {
		for _, rank := range ranks {
			deck = append(deck, rank+string(suit))
		}
	}
	Shuffle(deck)
	return deck
}

// Shuffle puts the cards of any game in a random order.
func Shuffle(deck []string) {
	rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
}

// Suit returns the suit of a card ("10H" -> "H"), or "" if it is not a card.
func Suit(card string) string {
	if len(card) < 2 {
		return ""
	}
	return card[len(card)-1:]
}

// Rank returns the rank of a card ("10H" -> "10"), or "" if it is not a card.
func Rank(card string) string {
	if len(card) < 2 {
		return ""
	}
	return strings.TrimRight(card, Suits)
}
