package durak

import (
	"errors"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/game/cards"
)

// position returns a game of a (attacker) and b (defender); hearts are trumps.
func position(phase GamePhase, a, b string, table map[string]string) *State {
	return &State{
		Players:    []Player{{"a", strings.Fields(a)}, {"b", strings.Fields(b)}},
		AttackerID: "a", DefenderID: "b", Phase: phase, TrumpCard: "2H", Table: table,
	}
}

func (s *State) copy() *State {
	c := *s
	c.Players = slices.Clone(s.Players)
	c.Table = maps.Clone(s.Table)
	return &c
}

func equal(a, b *State) bool {
	return a.AttackerID == b.AttackerID && a.DefenderID == b.DefenderID && a.Phase == b.Phase && a.Round == b.Round &&
		slices.EqualFunc(a.Players, b.Players, func(x, y Player) bool { return x.ID == y.ID && slices.Equal(x.Hand, y.Hand) }) &&
		slices.Equal(a.Deck, b.Deck) && slices.Equal(a.Pending, b.Pending) && maps.Equal(a.Table, b.Table) &&
		slices.Equal(a.Discarded, b.Discarded) && a.LastAttack == b.LastAttack && a.LastDefence == b.LastDefence &&
		maps.Equal(a.Defence, b.Defence) && maps.Equal(a.LastTable, b.LastTable)
}

func wantHands(t *testing.T, s *State, a, b string) {
	t.Helper()
	for i, want := range []string{a, b} {
		if got := strings.Join(s.Players[i].Hand, " "); got != want {
			t.Errorf("hand of %s = %q, want %q", s.Players[i].ID, got, want)
		}
	}
}

func TestIllegalMoves(t *testing.T) {
	selected := position(PhaseAttack, "6S 6C 6D 9D", "7S 8D", nil)
	selected.Pending = []string{"6S"}
	full := position(PhaseAttack, "6S 6C 6D", "7S 8D", nil)
	full.Pending = []string{"6S", "6C"}
	empty := position(PhaseAttack, "6S", "7S", nil)
	stranger := position(PhaseAttack, "6S", "7S", nil)
	stranger.AttackerID, stranger.Pending = "c", []string{"6S"}
	defend := position(PhaseDefend, "9D", "7S 8D", map[string]string{"6S": "", "6C": "7C"})
	pickup := position(PhasePickup, "9D", "7S 8D", map[string]string{"6S": ""})
	cleared := position(PhasePickup, "9D", "7S 8D", nil)
	missing := position(PhasePickup, "9D", "7S", map[string]string{"6S": ""})
	missing.DefenderID = "c"
	finished := position(PhaseFinished, "9D", "7S", nil)

	play := func(id, card, attackCard string) func(*State) error {
		return func(s *State) error { _, err := s.PlayCard(id, card, attackCard); return err }
	}
	choose := func(id, card, attackCard string) func(*State) error {
		return func(s *State) error { return s.SelectDefence(id, card, attackCard) }
	}
	unselect := func(id, card string) func(*State) error {
		return func(s *State) error { return s.UnselectCard(id, card) }
	}
	end := func(id string) func(*State) error { return func(s *State) error { return s.EndTurn(id) } }
	take := func(id string) func(*State) error { return func(s *State) error { return s.Pickup(id) } }

	for _, tt := range []struct {
		state *State
		move  func(*State) error
		want  string
	}{
		{selected, play("c", "6S", ""), "Player not found"},
		{selected, play("a", "AS", ""), "You don't have card AS"},
		{selected, play("b", "7S", ""), "Not your turn to attack"},
		{selected, play("a", "6S", ""), "already selected"},
		{selected, play("a", "9D", ""), "same value"},
		{full, play("a", "6D", ""), "more cards than the defender has (2 cards)"},
		{selected, unselect("b", "6S"), "Not your turn to attack"},
		{selected, unselect("a", "6C"), "not selected"},
		{defend, unselect("a", "9D"), "during attack phase"},
		{defend, play("a", "9D", ""), "same value"},
		{defend, play("b", "7S", ""), "must specify"},
		{defend, play("b", "7S", "KS"), "Invalid attack card"},
		{defend, play("b", "7S", "6C"), "already defended"},
		{defend, play("b", "8D", "6S"), "Card 8D cannot beat 6S"},
		{pickup, play("b", "7S", "6S"), "must pick up"},
		{defend, choose("a", "9D", "6S"), "Not your turn to defend"},
		{defend, choose("b", "7S", ""), "must specify"},
		{defend, choose("b", "7S", "6C"), "already defended"},
		{defend, choose("b", "8D", "6S"), "Card 8D cannot beat 6S"},
		{defend, choose("b", "8S", "6S"), "You don't have card 8S"},
		{defend, unselect("b", "7S"), "not selected"},
		{defend, end("b"), "Beat all the cards first"},
		{pickup, choose("b", "7S", "6S"), "must pick up"},
		{selected, choose("b", "7S", "6S"), "during defend phase"},
		{finished, play("b", "7S", ""), "Invalid game phase"},
		{selected, end("b"), "Not your turn to end"},
		{defend, end("a"), "during attack phase"},
		{empty, end("a"), "No cards selected"},
		{stranger, end("c"), "Player not found"},
		{defend, take("a"), "Only defender"},
		{selected, take("b"), "not in defend or pickup phase"},
		{cleared, take("b"), "No cards to pick up"},
		{missing, take("c"), "Player not found"},
		{defend, (*State).AttackOnTimeout, "Only an attack"},
	} {
		s := tt.state.copy()
		err := tt.move(s)
		var illegal *apperr.Error
		if !errors.As(err, &illegal) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("error = %v, want %q", err, tt.want)
		}
		if !equal(s, tt.state) {
			t.Errorf("%q: the rejected move changed the game: %+v", tt.want, s)
		}
	}
}

func TestIllegalMoveParams(t *testing.T) {
	s := position(PhaseDefend, "9D", "7S 6D", map[string]string{"8S": ""})
	_, err := s.PlayCard("b", "7S", "8S")
	e := apperr.From(err)
	if e.Code != apperr.CardCannotBeat || e.Params["card"] != "7S" || e.Params["attack_card"] != "8S" {
		t.Errorf("error = %+v", e)
	}
}

func TestAttack(t *testing.T) {
	s := position(PhaseAttack, "6S 6C 9D", "7S 8D", nil)
	for _, card := range []string{"6S", "6C"} {
		if over, err := s.PlayCard("a", card, ""); over || err != nil {
			t.Fatal(over, err)
		}
	}
	wantHands(t, s, "6S 6C 9D", "7S 8D") // selected cards stay in hand
	if err := s.EndTurn("a"); err != nil {
		t.Fatal(err)
	}
	wantHands(t, s, "9D", "7S 8D")
	if !maps.Equal(s.Table, map[string]string{"6S": "", "6C": ""}) || len(s.Pending) != 0 || s.Phase != PhaseDefend || s.CurrentPlayerID() != "b" {
		t.Errorf("after the attack: %+v", s)
	}
}

func TestUnselectCard(t *testing.T) {
	s := position(PhaseAttack, "6S 6C 9D", "7S 8D", nil)
	s.Pending = []string{"6S", "6C"}
	for _, card := range []string{"6S", "6C"} {
		if err := s.UnselectCard("a", card); err != nil {
			t.Fatal(err)
		}
	}
	wantHands(t, s, "6S 6C 9D", "7S 8D")
	if len(s.Pending) != 0 || s.CurrentPlayerID() != "a" {
		t.Errorf("after taking the cards back: %+v", s)
	}
	if _, err := s.PlayCard("a", "9D", ""); err != nil { // any rank can be chosen again
		t.Error(err)
	}
}

func TestAttackThatCannotBeBeaten(t *testing.T) {
	s := position(PhaseAttack, "KS 9D", "7S AC", nil)
	s.Pending = []string{"KS", "QS"} // a card that is not in hand is ignored
	if err := s.EndTurn("a"); err != nil || s.Phase != PhasePickup || len(s.Table) != 1 {
		t.Errorf("err=%v state=%+v", err, s)
	}
	s.DefenderID = "nobody"
	if s.defenderCanBeat() {
		t.Error("a missing defender cannot beat anything")
	}
}

func TestDefence(t *testing.T) {
	s := position(PhaseDefend, "9D", "7S 2H 8D", map[string]string{"6S": "", "AC": ""})
	s.Deck = strings.Fields("3C 4C 5C 6D 7D 8C 2H")
	if over, err := s.PlayCard("b", "2H", "AC"); over || err != nil { // the lowest trump beats an ace
		t.Fatal(over, err)
	}
	if s.Phase != PhaseDefend || s.Table["AC"] != "2H" || s.Round != 0 {
		t.Errorf("after the first card: %+v", s)
	}
	if over, err := s.PlayCard("b", "7S", "6S"); over || err != nil {
		t.Fatal(over, err)
	}
	if s.Phase != PhaseAttack || s.CurrentPlayerID() != "a" || s.Round != 0 || len(s.Table) != 2 {
		t.Errorf("the attacker must be able to throw in: %+v", s)
	}
	if err := s.EndTurn("a"); err != nil {
		t.Fatal(err)
	}
	if s.AttackerID != "b" || s.DefenderID != "a" || s.CurrentPlayerID() != "b" || s.Round != 1 || len(s.Table) != 0 {
		t.Errorf("after the defence: %+v", s)
	}
	if !slices.Equal(s.Discarded, []string{"6S", "7S", "AC", "2H"}) || s.LastAttack != "6S" || s.LastDefence != "7S" {
		t.Errorf("discarded=%v last=%s/%s", s.Discarded, s.LastAttack, s.LastDefence)
	}
	wantHands(t, s, "9D 3C 4C 5C 6D 7D", "8D 8C 2H") // the trump card is dealt last
}

func TestSelectedDefence(t *testing.T) {
	start := func() *State {
		return position(PhaseDefend, "6D 9D", "7S 2H 8D", map[string]string{"6S": "", "AC": ""})
	}
	choose := func(s *State, card, attackCard string) {
		t.Helper()
		if err := s.SelectDefence("b", card, attackCard); err != nil {
			t.Fatal(err)
		}
	}

	// The defender changes their mind, and the table does not show it
	s := start()
	choose(s, "2H", "6S")
	choose(s, "2H", "AC") // moved
	choose(s, "7S", "6S")
	if err := s.UnselectCard("b", "7S"); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(s.Defence, map[string]string{"AC": "2H"}) || s.Table["AC"] != "" || s.Phase != PhaseDefend {
		t.Errorf("chosen %v: %+v", s.Defence, s)
	}
	wantHands(t, s, "6D 9D", "7S 2H 8D")
	if err := s.EndTurn("b"); err == nil {
		t.Error("the turn has ended although a card is not beaten")
	}

	// A card thrown in meanwhile has to be beaten too
	choose(s, "7S", "6S")
	if _, err := s.PlayCard("a", "6D", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.EndTurn("b"); apperr.From(err).Code != apperr.NotAllBeaten || len(s.Defence) != 2 {
		t.Errorf("err = %v, chosen %v", err, s.Defence)
	}
	choose(s, "8D", "6D")
	if err := s.EndTurn("b"); err != nil {
		t.Fatal(err)
	}
	// The hand is empty, so the round is over at once
	want := map[string]string{"6S": "7S", "AC": "2H", "6D": "8D"}
	if s.AttackerID != "b" || len(s.Table) != 0 || len(s.Defence) != 0 || !maps.Equal(s.LastTable, want) || len(s.Discarded) != 6 {
		t.Errorf("after the defence: %+v", s)
	}

	// Another card for the same attack takes the place of the first one; the attacker may throw in after the turn
	s = position(PhaseDefend, "9D", "7S 8S KD", map[string]string{"6S": ""})
	choose(s, "8S", "6S")
	choose(s, "7S", "6S")
	if err := s.EndTurn("b"); err != nil || s.Phase != PhaseAttack || s.Table["6S"] != "7S" || len(s.LastTable) != 0 {
		t.Errorf("err=%v %+v", err, s)
	}
	wantHands(t, s, "9D", "8S KD")

	// The cards picked up do not include the chosen ones twice
	s = start()
	choose(s, "2H", "AC")
	if err := s.Pickup("b"); err != nil || len(s.Defence) != 0 {
		t.Errorf("err=%v %+v", err, s)
	}
	wantHands(t, s, "6D 9D", "7S 2H 8D 6S AC")
}

func TestDefendOnTimeout(t *testing.T) {
	for _, chosen := range []map[string]string{nil, {"6S": "7S"}, {"6S": "7S", "AC": "2H"}} {
		s := position(PhaseDefend, "9D", "7S 2H 8D", map[string]string{"6S": "", "AC": ""})
		s.Defence = chosen
		played, err := s.DefendOnTimeout()
		if err != nil || (len(played) == 2) != (len(chosen) == 2) || (len(s.Table) == 2) != (len(chosen) == 2) {
			t.Errorf("chosen %v: played %v, err=%v, %+v", chosen, played, err, s)
		}
	}
}

func TestThrowingIn(t *testing.T) {
	throw := func(s *State, card, wantErr string) {
		t.Helper()
		before := s.copy()
		_, err := s.PlayCard("a", card, "")
		switch {
		case wantErr == "" && err != nil:
			t.Fatalf("%s: %v", card, err)
		case wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr) || !equal(s, before)):
			t.Fatalf("%s: err = %v, want %q and no change", card, err, wantErr)
		}
	}

	// During the defence, with the ranks of both cards of a pair
	s := position(PhaseDefend, "6D 7D 9D 6C 7H", "8S 8D JD QD", map[string]string{"6S": "7S", "6H": ""})
	throw(s, "9D", "same value")
	throw(s, "7D", "")
	throw(s, "6D", "")
	throw(s, "6C", "")
	throw(s, "7H", "more cards than the defender has (4 cards)")
	if s.Phase != PhaseDefend || s.CurrentPlayerID() != "b" || len(s.Table) != 5 || len(s.Pending) != 0 {
		t.Errorf("after throwing in: %+v", s)
	}
	wantHands(t, s, "9D 7H", "8S 8D JD QD")

	// Whether the defender can beat is decided anew
	s = position(PhasePickup, "KD 9C", "AD 8S", map[string]string{"KS": ""})
	throw(s, "KD", "")
	if s.Phase != PhaseDefend {
		t.Errorf("phase = %s: the new card can be beaten", s.Phase)
	}
	if _, err := s.PlayCard("b", "AD", "KD"); err != nil {
		t.Fatal(err)
	}

	// After the defence: selected first, like the first attack
	s = position(PhaseDefend, "7D 9D", "7S 8D JD", map[string]string{"6S": ""})
	if over, err := s.PlayCard("b", "7S", "6S"); over || err != nil {
		t.Fatal(over, err)
	}
	throw(s, "9D", "same value")
	throw(s, "7D", "")
	if len(s.Pending) != 1 || len(s.Table) != 1 {
		t.Errorf("selected: %+v", s)
	}
	if err := s.EndTurn("a"); err != nil || s.Phase != PhaseDefend || len(s.Table) != 2 || s.Round != 0 {
		t.Errorf("err=%v %+v", err, s)
	}
	if _, err := s.PlayCard("b", "8D", "7D"); err != nil {
		t.Fatal(err)
	}
	if err := s.AttackOnTimeout(); err != nil || s.AttackerID != "b" || len(s.Discarded) != 4 {
		t.Errorf("the round must end by itself: err=%v %+v", err, s)
	}

	// No more than six cards in a round
	s = position(PhaseDefend, "8C 9C", "8H 9H 10H JH QH KH AH", map[string]string{"6S": "8S", "6C": "7C", "6D": "7D", "7S": "9S", "8D": "9D"})
	s.Table["7H"] = ""
	throw(s, "8C", "more than 6 cards")
	if over, err := s.PlayCard("b", "8H", "7H"); !over || err != nil {
		t.Errorf("nothing can be added: over=%v err=%v", over, err)
	}
}

func TestRoundEndsWhenNothingCanBeAdded(t *testing.T) {
	for name, s := range map[string]*State{
		"the defender has no cards": position(PhaseDefend, "7D 9D", "7S", map[string]string{"6S": ""}),
		"the attacker has no cards": position(PhaseDefend, "", "7S 9D", map[string]string{"6S": ""}),
	} {
		if over, err := s.PlayCard("b", "7S", "6S"); !over || err != nil || s.AttackerID != "b" || len(s.Table) != 0 {
			t.Errorf("%s: over=%v err=%v %+v", name, over, err, s)
		}
	}
}

func TestFirstAttacker(t *testing.T) {
	for _, tt := range []struct{ a, b, want string }{
		{"6S 9H", "7H AS", "b"},
		{"AS AH", "KS KD", "a"},
		{"6S", "7H", "b"},
		{"6S KH 10H", "JH", "a"},
		{"6S", "7S", "a"}, // no trumps
	} {
		players := []Player{{"a", strings.Fields(tt.a)}, {"b", strings.Fields(tt.b)}}
		if got := firstAttacker(players, "6H"); got != tt.want {
			t.Errorf("%s against %s: %s begins, want %s", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestPickup(t *testing.T) {
	s := position(PhasePickup, "9D", "8D", map[string]string{"6S": "7S", "6C": ""})
	s.LastAttack, s.LastDefence = "KS", "AS"
	if err := s.Pickup("b"); err != nil {
		t.Fatal(err)
	}
	wantHands(t, s, "9D", "8D 6C 6S 7S")
	if s.AttackerID != "a" || s.Phase != PhaseAttack || s.Round != 1 || s.LastAttack != "" || len(s.Discarded) != 0 {
		t.Errorf("after the pickup: %+v", s)
	}
}

func TestAttackOnTimeout(t *testing.T) {
	for _, tt := range []struct {
		name, hand, selected, played, left string
		phase                              GamePhase
	}{
		{"the lowest card", "KS 10D 7C 9D", "", "7C", "KS 10D 9D", PhaseDefend},
		{"trumps are the highest", "3H AC KS", "", "KS", "3H AC", PhaseDefend},
		{"the lowest trump", "KH 3H", "", "3H", "KH", PhaseDefend},
		{"the selected cards", "6C KS KD", "KS KD", "KD KS", "6C", PhaseDefend},
		{"a card that cannot be beaten", "AD KH", "", "AD", "KH", PhasePickup},
	} {
		s := position(PhaseAttack, tt.hand, "AS 8C 4H", nil)
		if tt.phase == PhasePickup {
			s = position(PhaseAttack, tt.hand, "AS 8C", nil)
		}
		s.Pending = strings.Fields(tt.selected)
		if err := s.AttackOnTimeout(); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := strings.Join(slices.Sorted(maps.Keys(s.Table)), " "); got != tt.played {
			t.Errorf("%s: played %q, want %q", tt.name, got, tt.played)
		}
		if got := strings.Join(s.Players[0].Hand, " "); got != tt.left || s.Phase != tt.phase || s.AttackerID != "a" || len(s.Pending) != 0 {
			t.Errorf("%s: hand %q, %+v", tt.name, got, s)
		}
	}
}

// The attacker takes cards from the deck before the defender, whichever of them comes first in Players.
func TestAttackerIsDealtFirst(t *testing.T) {
	end := map[string]func(*State) error{
		"beaten": func(s *State) error { _, err := s.PlayCard(s.DefenderID, "8S", "6S"); return err },
		"pickup": func(s *State) error { return s.Pickup(s.DefenderID) },
	}
	for name, finish := range end {
		for _, attacker := range []string{"a", "b"} {
			s := position(PhaseDefend, "9D", "8S", map[string]string{"6S": ""})
			if attacker == "b" {
				s = position(PhaseDefend, "8S", "9D", map[string]string{"6S": ""})
				s.AttackerID, s.DefenderID = "b", "a"
			}
			s.Deck = []string{"3C", "4C", "2H"} // fewer than the attacker needs
			if err := finish(s); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if got := *s.hand(attacker); len(got) != 4 || !slices.Contains(got, "2H") {
				t.Errorf("%s, attacker %s: hand = %v, want all cards of the deck", name, attacker, got)
			}
		}
	}
}

func TestResult(t *testing.T) {
	drawing := position(PhasePickup, "", "7S", map[string]string{"KS": ""}) // all the cards were thrown in
	drawing.Deck = []string{"2H"}
	for _, tt := range []struct {
		name  string
		state *State
		loser string
		over  bool
	}{
		{"both have cards", position(PhaseAttack, "6S", "7S", nil), "", false},
		{"only the defender has cards", position(PhasePickup, "", "7S", map[string]string{"KS": ""}), "b", true},
		{"only the attacker has cards", position(PhaseAttack, "6S", "", nil), "a", true},
		{"nobody has cards", position(PhaseAttack, "", "", nil), "", true},
		{"the attacker will draw cards", drawing, "", false},
		{"the last attack can be beaten", position(PhaseDefend, "", "7S", map[string]string{"6S": ""}), "", false},
	} {
		if loser, over := tt.state.Result(); loser != tt.loser || over != tt.over {
			t.Errorf("%s: loser=%q over=%v", tt.name, loser, over)
		}
	}
	if id := position(PhaseFinished, "", "", nil).CurrentPlayerID(); id != "" {
		t.Errorf("current player of a finished game = %q", id)
	}
}

// TestRandomGames plays random legal moves: the game always ends and no card is lost or duplicated.
func TestRandomGames(t *testing.T) {
	const maxMoves = 5000
	for seed := range uint64(300) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		deck := cards.NewDeck("6", "7", "8", "9", "10", "J", "Q", "K", "A")
		slices.Sort(deck)
		all := slices.Clone(deck)
		rnd.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
		s := &State{
			Players:    []Player{{"a", deck[:6:6]}, {"b", deck[6:12:12]}},
			AttackerID: "a", DefenderID: "b", Phase: PhaseAttack, TrumpCard: deck[len(deck)-1], Deck: deck[12:],
		}
		moves, over := 0, false
		for ; !over && moves < maxMoves; moves++ {
			randomMove(t, rnd, s)
			present := slices.Concat(s.Deck, s.Discarded, s.Players[0].Hand, s.Players[1].Hand)
			for attackCard, defence := range s.Table {
				present = append(present, attackCard)
				if defence != "" {
					present = append(present, defence)
				}
			}
			if slices.Sort(present); !slices.Equal(present, all) {
				t.Fatalf("seed %d, move %d: cards lost or duplicated: %+v", seed, moves, s)
			}
			_, over = s.Result()
		}
		if !over {
			t.Fatalf("seed %d: not finished in %d moves", seed, maxMoves)
		}
	}
}

func randomMove(t *testing.T, rnd *rand.Rand, s *State) {
	t.Helper()
	if s.Phase != PhaseAttack && rnd.IntN(3) == 0 { // the attacker throws in what fits
		for _, card := range *s.hand(s.AttackerID) {
			if _, err := s.PlayCard(s.AttackerID, card, ""); err == nil {
				return
			}
		}
	}
	id := s.CurrentPlayerID()
	hand := slices.Clone(*s.hand(id))
	rnd.Shuffle(len(hand), func(i, j int) { hand[i], hand[j] = hand[j], hand[i] })
	var err error
	switch {
	case s.Phase == PhaseAttack && rnd.IntN(20) == 0:
		err = s.AttackOnTimeout()
	case s.Phase == PhaseAttack && len(s.Pending) > 0 && rnd.IntN(2) == 0:
		err = s.EndTurn(id)
	case s.Phase == PhaseAttack:
		for _, card := range hand {
			if _, e := s.PlayCard(id, card, ""); e == nil {
				return
			}
		}
		err = s.EndTurn(id)
	default:
		if rnd.IntN(10) > 0 { // sometimes the defender gives in
			for attackCard := range s.Table {
				for _, card := range hand {
					if rnd.IntN(2) == 0 {
						if s.SelectDefence(id, card, attackCard) == nil && s.EndTurn(id) == nil {
							return
						}
						continue
					}
					if _, e := s.PlayCard(id, card, attackCard); e == nil {
						return
					}
				}
			}
		}
		err = s.Pickup(id)
	}
	if err != nil {
		t.Fatalf("no legal move: %v in %+v", err, s)
	}
}

func TestAttackOrder(t *testing.T) {
	s := &State{
		Players: []Player{
			{ID: "ann", Hand: []string{"9S", "10H", "9C", "JD", "AD"}},
			{ID: "bob", Hand: []string{"10S", "JH", "10C", "QD", "KD"}},
		},
		AttackerID: "ann", DefenderID: "bob", Phase: PhaseAttack, TrumpCard: "6H", Deck: []string{"6H"},
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	play := func(player, card, attackCard string) {
		t.Helper()
		_, err := s.PlayCard(player, card, attackCard)
		do(err)
	}
	want := func(cards ...string) {
		t.Helper()
		if got := s.AttackOrder(); !slices.Equal(got, cards) {
			t.Fatalf("order = %v, want %v", got, cards)
		}
	}
	want()
	play("ann", "9S", "")
	play("ann", "9C", "")
	do(s.EndTurn("ann"))
	want("9S", "9C")
	play("bob", "10S", "9S")
	play("ann", "10H", "") // thrown in; it would be the first by the alphabet
	want("9S", "9C", "10H")

	// A game from before the order was stored
	old := *s
	old.Order = []string{"10H"}
	if got := old.AttackOrder(); !slices.Equal(got, []string{"9C", "9S", "10H"}) {
		t.Errorf("order of an old game = %v", got)
	}

	play("bob", "10C", "9C")
	play("bob", "JH", "10H")
	play("ann", "JD", "") // after a defence
	do(s.EndTurn("ann"))
	want("9S", "9C", "10H", "JD")
	do(s.Pickup("bob"))
	want()

	// The round ends at once, because the attacker has no cards: the players are shown the last table
	s.Players[0].Hand, s.Players[1].Hand, s.Deck = nil, []string{"10S", "JD", "9D"}, []string{"AS", "KS", "QS"}
	s.Phase, s.Table = PhaseDefend, map[string]string{"9H": "10H", "9S": ""}
	s.Order = []string{"9S", "9H"}
	do(s.SelectDefence("bob", "10S", "9S"))
	do(s.EndTurn("bob"))
	if len(s.Table) != 0 || len(s.LastTable) != 2 {
		t.Fatalf("table = %v, last table = %v", s.Table, s.LastTable)
	}
	want("9S", "9H")
	play("bob", "JD", "")
	do(s.EndTurn("bob"))
	want("JD")
}
