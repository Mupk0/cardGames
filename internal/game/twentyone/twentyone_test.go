package twentyone

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/game/cards"
)

const ann, bob = "ann", "bob" // bob deals

func position(player, dealer, deck []string) *State {
	return &State{
		Players:  []Player{{ID: ann, Hand: player}, {ID: bob, Hand: dealer}},
		DealerID: bob, Number: 1, Deck: deck,
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Errorf("error = %v, want the code %s", err, code)
	}
}

func TestPoints(t *testing.T) {
	for _, tt := range []struct {
		hand                    []string
		points                  int
		twoAces, bust, complete bool
	}{
		{nil, 0, false, false, false},
		{[]string{"6S", "7H", "8D"}, 21, false, false, true},
		{[]string{"9C", "10C"}, 19, false, false, false},
		{[]string{"JS", "QS", "KS", "AS"}, 20, false, false, false},
		{[]string{"10S", "AD"}, 21, false, false, true},
		{[]string{"AS", "AD"}, 22, true, false, true},
		{[]string{"10S", "10D", "JS"}, 22, false, true, true},
		{[]string{"AS", "AD", "JS"}, 24, false, true, true},
	} {
		if p, a, b, c := Points(tt.hand), IsTwoAces(tt.hand), IsBust(tt.hand), IsComplete(tt.hand); p != tt.points || a != tt.twoAces || b != tt.bust || c != tt.complete {
			t.Errorf("%v: %d points, two aces %t, bust %t, complete %t", tt.hand, p, a, b, c)
		}
	}
	for _, card := range cards.NewDeck("6", "7", "8", "9", "10", "J", "Q", "K", "A") {
		if Points([]string{card}) == 0 {
			t.Errorf("%s has no points", card)
		}
	}
}

func checkDeal(t *testing.T, s *State) {
	t.Helper()
	all := slices.Clone(s.Deck)
	for _, p := range s.Players {
		if len(p.Hand) != 2 {
			t.Errorf("%s has %v", p.ID, p.Hand)
		}
		all = append(all, p.Hand...)
	}
	slices.Sort(all)
	if n := len(slices.Compact(all)); n != 36 {
		t.Errorf("%d different cards", n)
	}
	if s.DealersTurn || s.CurrentPlayerID() == s.DealerID {
		t.Error("the dealer moves first")
	}
}

func TestNew(t *testing.T) {
	dealers := map[string]bool{}
	for range 200 {
		s, err := New([]string{ann, bob})
		must(t, err)
		checkDeal(t, s)
		if s.Number != 1 || s.LastDeal != nil {
			t.Fatalf("state = %+v", s)
		}
		dealers[s.DealerID] = true
	}
	if len(dealers) != 2 {
		t.Errorf("only %v deals first", dealers)
	}
	for _, ids := range [][]string{nil, {ann}, {ann, bob, "eve"}} {
		if _, err := New(ids); err == nil {
			t.Errorf("started with the players %v", ids)
		}
	}
}

func TestWhoWinsTheDeal(t *testing.T) {
	for name, tt := range map[string]struct {
		player, dealer []string
		winner         string
	}{
		"player is closer":            {[]string{"10S", "9S"}, []string{"10D", "8D"}, ann},
		"dealer is closer":            {[]string{"10S", "7S"}, []string{"10D", "8D"}, bob},
		"equal":                       {[]string{"10S", "8S"}, []string{"10D", "8D"}, bob},
		"both have 21":                {[]string{"10S", "AS"}, []string{"10D", "AD"}, bob},
		"two aces against 21":         {[]string{"AS", "AC"}, []string{"10D", "AD"}, ann},
		"21 against two aces":         {[]string{"10S", "AS"}, []string{"AH", "AD"}, bob},
		"two aces of both":            {[]string{"AS", "AC"}, []string{"AH", "AD"}, bob},
		"few points are not a defeat": {[]string{"JS", "QS"}, []string{"JD", "JC"}, ann},
	} {
		s := position(tt.player, tt.dealer, []string{"6H"})
		must(t, s.Stand(ann))
		if s.CurrentPlayerID() != bob || s.LastDeal != nil {
			t.Fatalf("%s: the dealer must move: %+v", name, s)
		}
		must(t, s.Stand(bob))
		want := &Deal{DealerID: bob, WinnerID: tt.winner, Hands: map[string][]string{ann: tt.player, bob: tt.dealer}}
		if !reflect.DeepEqual(s.LastDeal, want) {
			t.Errorf("%s: last deal = %+v, want %+v", name, s.LastDeal, want)
		}
		if s.player(tt.winner).Won != 1 || s.player(s.opponent(tt.winner)).Won != 0 {
			t.Errorf("%s: players = %+v", name, s.Players)
		}
		if s.DealerID != ann || s.Number != 2 {
			t.Errorf("%s: deal %d of %s, want the second one of the other player", name, s.Number, s.DealerID)
		}
		checkDeal(t, s)
	}
}

func TestTakingCards(t *testing.T) {
	s := position([]string{"6S", "7S"}, []string{"10D", "6D"}, []string{"JH", "9H", "KH"})
	must(t, s.Take(ann))
	if got := s.player(ann).Hand; !slices.Equal(got, []string{"6S", "7S", "JH"}) || s.CurrentPlayerID() != bob || len(s.Deck) != 2 {
		t.Fatalf("hand %v, next is %s, deck %v", got, s.CurrentPlayerID(), s.Deck)
	}
	must(t, s.Stand(bob))
	must(t, s.Take(ann)) // 24: nobody else has to move
	if s.LastDeal == nil || s.LastDeal.WinnerID != bob || len(s.LastDeal.Hands[ann]) != 4 {
		t.Errorf("last deal = %+v", s.LastDeal)
	}

	s = position([]string{"6S", "7S"}, []string{"10D", "9D"}, []string{"JH", "KH"})
	must(t, s.Stand(ann))
	must(t, s.Take(bob)) // 21
	wantCode(t, s.Take(bob), apperr.HandComplete)
	if s.LastDeal != nil || s.CurrentPlayerID() != bob {
		t.Error("the turn has ended by itself")
	}

	s = position([]string{"6S", "7S"}, []string{"10D", "9D"}, []string{"KH"})
	must(t, s.Stand(ann))
	must(t, s.Take(bob)) // 23
	if s.LastDeal == nil || s.LastDeal.WinnerID != ann {
		t.Errorf("last deal = %+v", s.LastDeal)
	}
}

func TestPlayersTakeCardsInTurn(t *testing.T) {
	s := position([]string{"6S", "JS"}, []string{"6D", "JD"}, []string{"JH", "JC", "QH", "QC", "QS"})
	for i, id := range []string{ann, bob, ann} {
		if s.CurrentPlayerID() != id {
			t.Fatalf("move %d: next is %s", i, s.CurrentPlayerID())
		}
		must(t, s.Take(id))
	}
	must(t, s.Stand(bob))
	for range 2 { // the other one has stopped, so there is nobody to wait for
		if s.CurrentPlayerID() != ann || !s.player(bob).Stopped {
			t.Fatalf("state = %+v", s)
		}
		must(t, s.Take(ann))
	}
	must(t, s.Stand(ann))
	if s.LastDeal == nil || s.LastDeal.WinnerID != ann || s.Players[0].Stopped || s.Players[1].Stopped {
		t.Errorf("state = %+v", s)
	}
}

func TestRejectedMovesChangeNothing(t *testing.T) {
	check := func(s *State, code string, moves ...func() error) {
		t.Helper()
		before, _ := json.Marshal(s)
		for _, move := range moves {
			wantCode(t, move(), code)
		}
		if after, _ := json.Marshal(s); string(after) != string(before) {
			t.Errorf("changed from %s to %s", before, after)
		}
	}
	s := position([]string{"AS", "AC"}, []string{"10D", "9D"}, []string{"KH"})
	check(s, apperr.NotYourTurn, func() error { return s.Take(bob) }, func() error { return s.Stand(bob) }, func() error { return s.Take("eve") })
	check(s, apperr.HandComplete, func() error { return s.Take(ann) })
	must(t, s.Stand(ann))
	check(s, apperr.NotYourTurn, func() error { return s.Take(ann) }, func() error { return s.Stand(ann) })
	s = position(nil, nil, nil)
	s.Players[0].Won = DealsToWin
	check(s, apperr.WrongPhase, func() error { return s.Take(ann) }, func() error { return s.Stand(bob) })
}

func TestLastDealEndsTheGame(t *testing.T) {
	s := position([]string{"10S", "9S"}, []string{"10D", "8D"}, []string{"6H"})
	s.Players[0].Won, s.Players[1].Won, s.Number = 4, 4, 9
	if _, over := s.Result(); over {
		t.Fatal("over too early")
	}
	must(t, s.Stand(ann))
	must(t, s.Stand(bob))
	if loser, over := s.Result(); !over || loser != bob {
		t.Errorf("loser %q, over %t", loser, over)
	}
	if s.CurrentPlayerID() != "" || s.Number != 9 || s.LastDeal == nil || s.Players[0].Hand != nil || s.Deck != nil {
		t.Errorf("state = %+v", s)
	}
}

// Games in progress are stored in this form, so it must stay readable.
func TestSavedFormat(t *testing.T) {
	const saved = `{"players":[{"id":"ann","hand":["6S","9D"],"won":2},{"id":"bob","hand":["7S","KC"],"won":0}],"dealer_id":"bob","deal":3,` +
		`"deck":["AS","JH"],"dealers_turn":true,"last_deal":{"dealer_id":"ann","winner_id":"ann","hands":{"ann":["10S"],"bob":["6C"]}}}`
	var s State
	must(t, json.Unmarshal([]byte(saved), &s))
	data, err := json.Marshal(&s)
	must(t, err)
	if string(data) != saved {
		t.Errorf("saved as %s\nwant     %s", data, saved)
	}
	if s.CurrentPlayerID() != bob {
		t.Errorf("current player = %q", s.CurrentPlayerID())
	}
}

// Whatever the players do, every game ends within nine deals.
func TestGamesEnd(t *testing.T) {
	for limit := 4; limit <= 24; limit++ { // take cards below it
		for range 50 {
			s, err := New([]string{ann, bob})
			must(t, err)
			for {
				id := s.CurrentPlayerID()
				if id == "" {
					break
				}
				if hand := s.player(id).Hand; !IsComplete(hand) && Points(hand) < limit {
					must(t, s.Take(id))
				} else {
					must(t, s.Stand(id))
				}
			}
			if won := s.Players[0].Won + s.Players[1].Won; won != s.Number || s.Number < DealsToWin || s.Number > 2*DealsToWin-1 {
				t.Fatalf("%d deals won in %d", won, s.Number)
			}
		}
	}
}
