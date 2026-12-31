package uno

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"
)

const ann, bob = "ann", "bob"

// position is a game with a red five on the table, in which ann moves.
func position(anns, bobs, deck string) *State {
	return &State{
		Players:  []Player{{ID: ann, Hand: strings.Fields(anns)}, {ID: bob, Hand: strings.Fields(bobs)}},
		PlayerID: ann, Deck: strings.Fields(deck), Played: []string{"R5a"}, Color: "R",
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantHand(t *testing.T, s *State, id, want string) {
	t.Helper()
	if got := strings.Join(s.player(id).Hand, " "); got != want {
		t.Errorf("%s has %q, want %q", id, got, want)
	}
}

func TestDeck(t *testing.T) {
	deck := NewDeck()
	slices.Sort(deck)
	if len(deck) != 108 || len(slices.Compact(deck)) != 108 {
		t.Fatalf("%d cards: %v", len(deck), deck)
	}
	count := map[string]int{}
	for _, card := range NewDeck() {
		count[Color(card)]++
		count[Value(card)]++
	}
	for name, want := range map[string]int{"": 8, "Y": 25, "0": 4, "7": 8, "S": 8, "D": 8, "W": 4, "F": 4} {
		if count[name] != want {
			t.Errorf("%d cards of %q, want %d", count[name], name, want)
		}
	}
	for card, want := range map[string]bool{"R7a": true, "RRb": true, "Wd": true, "R0b": false, "We": false, "7S": false, "": false} {
		if IsCard(card) != want {
			t.Errorf("IsCard(%q) = %t", card, !want)
		}
	}
	if IsColor("") || IsColor("RY") || IsColor("W") || !IsColor("B") {
		t.Error("wrong colors")
	}
}

func TestNew(t *testing.T) {
	first := map[string]bool{}
	for range 200 {
		s, err := New([]string{ann, bob})
		must(t, err)
		if len(s.Players[0].Hand) != 7 || len(s.Players[1].Hand) != 7 || len(s.Deck) != 93 || !IsNumber(s.Top()) || s.Color != Color(s.Top()) {
			t.Fatalf("state = %+v", s)
		}
		first[s.CurrentPlayerID()] = true
	}
	if !first[ann] || !first[bob] {
		t.Errorf("always the same player goes first: %v", first)
	}
	if _, err := New([]string{ann}); err == nil {
		t.Error("started with one player")
	}
}

func TestPlay(t *testing.T) {
	for _, tt := range []struct {
		card, color string
		next        string
		inPlay      string
		bobs        string
	}{
		{"R1a", "", bob, "R", "Y1a"},
		{"R1a", "B", bob, "R", "Y1a"}, // a color of its own cannot be changed
		{"G5a", "", bob, "G", "Y1a"},
		{"RSa", "", ann, "R", "Y1a"},
		{"RRa", "", ann, "R", "Y1a"},
		{"RDa", "", ann, "R", "Y1a Y2a Y3a"},
		{"Wa", "B", bob, "B", "Y1a"},
	} {
		s := position("R1a G5a RSa RRa RDa Wa", "Y1a", "Y2a Y3a Y4a")
		must(t, s.Play(ann, tt.card, tt.color))
		if s.CurrentPlayerID() != tt.next || s.Color != tt.inPlay || s.Top() != tt.card || slices.Contains(s.player(ann).Hand, tt.card) {
			t.Errorf("%s: %+v", tt.card, s)
		}
		wantHand(t, s, bob, tt.bobs)
	}

	s := position("Fa B1a", "Y1a", "Y2a Y3a Y4a Y5a Y6a")
	must(t, s.Play(ann, "Fa", "G"))
	wantHand(t, s, bob, "Y1a Y2a Y3a Y4a Y5a")
	if s.CurrentPlayerID() != ann || s.Color != "G" {
		t.Errorf("after a draw four: %+v", s)
	}
}

func TestSameValueOfSpecialCards(t *testing.T) {
	s := position("GSa B1a", "Y1a", "")
	s.Played = []string{"RSa"}
	must(t, s.Play(ann, "GSa", ""))
	s = position("G1a Wb", "Y1a", "")
	s.Played, s.Color = []string{"Wa"}, "G"
	must(t, s.Play(ann, "G1a", ""))
}

func TestRejectedMovesChangeNothing(t *testing.T) {
	drawn := func(s *State) { s.Drawn = "R2a" }
	for name, tt := range map[string]struct {
		change func(*State)
		move   func(*State) error
		code   string
	}{
		"not in turn":      {nil, func(s *State) error { return s.Play(bob, "R3a", "") }, apperr.NotYourTurn},
		"draw not in turn": {nil, func(s *State) error { return s.Draw(bob) }, apperr.NotYourTurn},
		"not in the hand":  {nil, func(s *State) error { return s.Play(ann, "R3a", "") }, apperr.CardNotInHand},
		"does not fit":     {nil, func(s *State) error { return s.Play(ann, "G1a", "") }, apperr.CardNotPlayable},
		"no color":         {nil, func(s *State) error { return s.Play(ann, "Wa", "") }, apperr.ColorRequired},
		"wrong color":      {nil, func(s *State) error { return s.Play(ann, "Wa", "W") }, apperr.ColorRequired},
		"has the color":    {nil, func(s *State) error { return s.Play(ann, "Fa", "R") }, apperr.WildFourNotAllowed},
		"pass at once":     {nil, func(s *State) error { return s.Pass(ann) }, apperr.DrawFirst},
		"draw twice":       {drawn, func(s *State) error { return s.Draw(ann) }, apperr.AlreadyDrawn},
		"not the drawn":    {drawn, func(s *State) error { return s.Play(ann, "R1a", "") }, apperr.OnlyDrawnCard},
		"pass not in turn": {drawn, func(s *State) error { return s.Pass(bob) }, apperr.NotYourTurn},
		"over":             {func(s *State) { s.Players[1].Hand = nil }, func(s *State) error { return s.Draw(ann) }, apperr.WrongPhase},
	} {
		s := position("R1a G1a Wa Fa R2a", "R3a", "R4a")
		if tt.change != nil {
			tt.change(s)
		}
		before, _ := json.Marshal(s)
		var e *apperr.Error
		if err := tt.move(s); !errors.As(err, &e) || e.Code != tt.code {
			t.Errorf("%s: %v, want the code %s", name, err, tt.code)
		}
		if after, _ := json.Marshal(s); string(after) != string(before) {
			t.Errorf("%s: %s became %s", name, before, after)
		}
	}
}

func TestDraw(t *testing.T) {
	s := position("G1a", "Y1a", "R2a B2a Fa")
	must(t, s.Draw(ann))
	if s.Drawn != "R2a" || s.CurrentPlayerID() != ann {
		t.Fatalf("a card that fits: %+v", s)
	}
	must(t, s.Pass(ann))
	if s.Drawn != "" || s.CurrentPlayerID() != bob {
		t.Errorf("after passing: %+v", s)
	}
	wantHand(t, s, ann, "G1a R2a")

	must(t, s.Draw(bob))
	if s.Drawn != "" || s.CurrentPlayerID() != ann {
		t.Errorf("a card that does not fit: %+v", s)
	}
	must(t, s.Draw(ann)) // a draw four next to a red card
	if s.Drawn != "" || s.CurrentPlayerID() != bob {
		t.Errorf("a draw four that is not allowed: %+v", s)
	}

	s = position("G1a", "Y1a", "Fa B2a B3a B4a B5a")
	must(t, s.Draw(ann))
	must(t, s.Play(ann, "Fa", "Y"))
	if s.Drawn != "" || s.CurrentPlayerID() != ann || len(s.player(bob).Hand) != 5 {
		t.Errorf("the drawn card is played: %+v", s)
	}
}

func TestPlayedCardsBecomeTheDeck(t *testing.T) {
	s := position("RDa G1a", "Y1a", "Y2a")
	s.Played = []string{"B1a", "B2a", "R5a"}
	must(t, s.Play(ann, "RDa", ""))
	if len(s.player(bob).Hand) != 3 || len(s.Deck) != 2 || !slices.Equal(s.Played, []string{"RDa"}) {
		t.Errorf("state = %+v", s)
	}
	if slices.Contains(s.Deck, "RDa") {
		t.Error("the top card is in the deck")
	}
}

func TestEnd(t *testing.T) {
	s := position("RDa", "Y1a", "Y2a Y3a")
	must(t, s.Play(ann, "RDa", ""))
	if loser, over := s.Result(); loser != bob || !over || s.CurrentPlayerID() != "" {
		t.Errorf("loser %q, over %t", loser, over)
	}
	wantHand(t, s, bob, "Y1a")

	s = position("G1a", "Y1a", "")
	must(t, s.Draw(ann))
	if _, over := s.Result(); over || s.CurrentPlayerID() != bob {
		t.Fatalf("over after one player: %+v", s)
	}
	must(t, s.Draw(bob))
	if loser, over := s.Result(); loser != "" || !over {
		t.Errorf("nobody can go on: loser %q, over %t", loser, over)
	}

	s = position("G1a R1a", "R2a Y1a", "")
	must(t, s.Draw(ann))
	must(t, s.Play(bob, "R2a", ""))
	if s.Stuck != 0 {
		t.Error("the game goes on, but the turns without a card are still counted")
	}
}

// Random moves must keep all the cards and end the game.
func TestRandomGames(t *testing.T) {
	for range 200 {
		s, err := New([]string{ann, bob})
		must(t, err)
		for moves := 0; s.CurrentPlayerID() != ""; moves++ {
			if moves > 20000 {
				t.Fatal("the game does not end")
			}
			id, played := s.CurrentPlayerID(), false
			for _, card := range s.player(id).Hand {
				if s.Play(id, card, "G") == nil {
					played = true
					break
				}
			}
			if !played {
				must(t, s.Draw(id))
			}
			all := slices.Concat(s.Players[0].Hand, s.Players[1].Hand, s.Deck, s.Played)
			want := NewDeck()
			slices.Sort(all)
			slices.Sort(want)
			if !slices.Equal(all, want) {
				t.Fatalf("cards are lost: %v", all)
			}
			data, err := json.Marshal(s)
			must(t, err)
			restored := &State{}
			must(t, json.Unmarshal(data, restored))
			if again, _ := json.Marshal(restored); !reflect.DeepEqual(again, data) {
				t.Fatalf("saved as %s, then %s", data, again)
			}
		}
	}
}

func TestIsFullDeck(t *testing.T) {
	deck := NewDeck()
	slices.Reverse(deck)
	if !IsFullDeck(deck) {
		t.Error("the order matters")
	}
	twice, unknown := slices.Clone(deck), slices.Clone(deck)
	twice[0], unknown[0] = twice[1], "R0b"
	for name, cards := range map[string][]string{"empty": nil, "short": deck[1:], "long": append(slices.Clone(deck), "R1a"), "twice": twice, "unknown": unknown} {
		if IsFullDeck(cards) {
			t.Errorf("%s: accepted", name)
		}
	}
}
