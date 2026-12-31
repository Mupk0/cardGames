package games

import (
	"encoding/json"
	"testing"

	"github.com/Mupk0/cardGames/internal/game/poker"
)

// Every action decodes the stored position.
func BenchmarkDecode(b *testing.B) {
	for kind := range All() {
		p, err := All().New(kind, []string{ann, bob})
		if err != nil {
			b.Fatal(err)
		}
		data, err := json.Marshal(p)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := All().Decode(kind, data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A showdown is the message with the most combinations.
func BenchmarkPokerView(b *testing.B) {
	hand, other := []string{"AH", "KD"}, []string{"QS", "QD"}
	board := []string{"KH", "9C", "4H", "7S", "2D"}
	p := pokerPosition{&poker.State{
		Players:  []poker.Player{{ID: ann, Hand: hand}, {ID: bob, Hand: other}},
		DealerID: ann, ToMove: ann, Number: 2, Board: board,
		LastHands: []poker.FinishedHand{{Number: 1, DealerID: bob, Board: board, Hands: map[string][]string{ann: hand, bob: other}}},
	}}
	b.ReportAllocs()
	for b.Loop() {
		p.View(ann, Table{})
	}
}

func BenchmarkPokerEquity(b *testing.B) {
	board := []string{"KH", "9C", "4H", "7S", "2D"}
	for name, n := range map[string]int{"preflop": 0, "flop": 3, "turn": 4, "river": 5} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				poker.Equity([]string{"AH", "KD"}, board[:n], botDeals)
			}
		})
	}
}
