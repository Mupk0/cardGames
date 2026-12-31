package poker

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Mupk0/cardGames/internal/apperr"
)

const (
	ann, bob = "ann", "bob" // ann deals
	allChips = 2 * StartingStack
)

const (
	annWins = "2D 3D 7C 8S 10H" // with aces against kings
	divided = "10S JS QS KS AS"
)

// position is the beginning of a hand after the blinds. The cards of the board are those that will be opened.
func position(number, annStack, bobStack int, board string) *State {
	s := &State{
		Players:  []Player{{ID: ann, Stack: annStack}, {ID: bob, Stack: bobStack}},
		DealerID: ann, Number: number - 1,
	}
	s.deal()
	s.Players[0].Hand, s.Players[1].Hand = []string{"AH", "AD"}, []string{"KH", "KD"}
	s.Deck = strings.Fields(board)
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code string, params apperr.Params) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Code != code || !reflect.DeepEqual(e.Params, params) {
		t.Errorf("error = %v, want the code %s with %v", err, code, params)
	}
}

func wantChips(t *testing.T, s *State, annStack, bobStack, annBet, bobBet, pot int) {
	t.Helper()
	a, b := s.player(ann), s.player(bob)
	got, want := []int{a.Stack, b.Stack, a.Bet, b.Bet, s.Pot}, []int{annStack, bobStack, annBet, bobBet, pot}
	if !slices.Equal(got, want) {
		t.Errorf("stacks, bets and pot = %v, want %v", got, want)
	}
}

func wantTurn(t *testing.T, s *State, playerID string, open int) {
	t.Helper()
	if s.CurrentPlayerID() != playerID || len(s.Board) != open {
		t.Errorf("%q is to move with %d open cards, want %q and %d", s.CurrentPlayerID(), len(s.Board), playerID, open)
	}
}

func wantLimits(t *testing.T, s *State, from, to int, ok bool) {
	t.Helper()
	if f, l, can := s.RaiseLimits(); f != from || l != to || can != ok {
		t.Errorf("limits = %d, %d, %t, want %d, %d, %t", f, l, can, from, to, ok)
	}
}

func TestNew(t *testing.T) {
	dealers := map[string]bool{}
	for range 100 {
		s, err := New([]string{ann, bob})
		must(t, err)
		dealers[s.DealerID] = true
		all := slices.Clone(s.Deck)
		for _, p := range s.Players {
			if len(p.Hand) != 2 {
				t.Errorf("%s has %v", p.ID, p.Hand)
			}
			all = append(all, p.Hand...)
		}
		slices.Sort(all)
		if n := len(slices.Compact(all)); n != 9 {
			t.Errorf("%d different cards, want 9", n)
		}
		if s.Number != 1 || s.LastHands != nil || s.CurrentPlayerID() != s.DealerID || s.ToCall() != 10 {
			t.Fatalf("state = %+v", s)
		}
		if p, o := s.player(s.DealerID), s.opponent(s.DealerID); p.Bet != 10 || p.Stack != 1490 || o.Bet != 20 || o.Stack != 1480 {
			t.Fatalf("blinds of %+v and %+v", p, o)
		}
	}
	if len(dealers) != 2 {
		t.Error("the same player always deals first")
	}
	if _, err := New([]string{ann}); err == nil {
		t.Error("a game of one player")
	}
}

func TestBlinds(t *testing.T) {
	for _, tt := range []struct{ hand, small, big, next int }{
		{1, 10, 20, 6}, {5, 10, 20, 6}, {6, 15, 30, 11}, {12, 25, 50, 16}, {36, 200, 400, 41}, {55, 750, 1500, 56}, {56, 1500, 3000, 0}, {1000, 1500, 3000, 0},
	} {
		if small, big := Blinds(tt.hand); small != tt.small || big != tt.big || NextLevel(tt.hand) != tt.next {
			t.Errorf("hand %d: %d/%d until %d", tt.hand, small, big, NextLevel(tt.hand))
		}
	}
}

// The dealer moves first before the flop and second after it, and the big blind may raise after a call.
func TestCourseOfAHand(t *testing.T) {
	s := position(1, 1500, 1500, annWins)
	wantChips(t, s, 1490, 1480, 10, 20, 0)
	wantTurn(t, s, ann, 0)
	must(t, s.Call(ann))
	wantTurn(t, s, bob, 0)
	wantLimits(t, s, 40, 1500, true)
	must(t, s.Check(bob))
	wantChips(t, s, 1480, 1480, 0, 0, 40)
	for _, open := range []int{3, 4} {
		wantTurn(t, s, bob, open)
		must(t, s.Check(bob))
		wantTurn(t, s, ann, open)
		must(t, s.Check(ann))
	}
	wantTurn(t, s, bob, 5)
	must(t, s.RaiseTo(bob, 100))
	wantTurn(t, s, ann, 5)
	must(t, s.Call(ann))

	want := []FinishedHand{{
		Number: 1, DealerID: ann, Board: strings.Fields(annWins), Pot: 240, WinnerID: ann,
		Hands: map[string][]string{ann: {"AH", "AD"}, bob: {"KH", "KD"}},
	}}
	if !reflect.DeepEqual(s.LastHands, want) {
		t.Errorf("last hands = %+v", s.LastHands)
	}
	if s.Number != 2 || s.DealerID != bob {
		t.Errorf("hand %d is dealt by %s", s.Number, s.DealerID)
	}
	wantTurn(t, s, bob, 0)
	wantChips(t, s, 1620-20, 1380-10, 20, 10, 0)

	// The end of the last hand stays known until another one ends
	must(t, s.Call(bob))
	must(t, s.Check(ann))
	if len(s.LastHands) != 1 || s.LastHands[0].Number != 1 {
		t.Errorf("last hands = %+v", s.LastHands)
	}
	must(t, s.Fold(ann))
	if len(s.LastHands) != 1 || s.LastHands[0].Number != 2 {
		t.Errorf("last hands = %+v", s.LastHands)
	}
}

func TestFoldShowsNoCards(t *testing.T) {
	s := position(12, 1620, 1380, annWins)
	must(t, s.RaiseTo(ann, 125))
	must(t, s.Call(bob))
	must(t, s.RaiseTo(bob, 120))
	must(t, s.Fold(ann))
	want := []FinishedHand{{Number: 12, DealerID: ann, Board: []string{"2D", "3D", "7C"}, Pot: 250, WinnerID: bob}}
	if !reflect.DeepEqual(s.LastHands, want) {
		t.Errorf("last hands = %+v", s.LastHands)
	}
	wantChips(t, s, 1495-50, 1505-25, 50, 25, 0)
}

func TestRaises(t *testing.T) {
	s := position(12, 1620, 1380, annWins) // 25/50
	wantLimits(t, s, 100, 1380, true)
	wantCode(t, s.RaiseTo(ann, 99), apperr.RaiseTooSmall, apperr.Params{"min": 100})
	wantCode(t, s.RaiseTo(ann, 1381), apperr.RaiseTooLarge, apperr.Params{"max": 1380})
	wantCode(t, s.Check(ann), apperr.CannotCheck, nil)
	wantCode(t, s.Call(bob), apperr.NotYourTurn, nil)
	must(t, s.RaiseTo(ann, 125)) // by 75
	wantLimits(t, s, 200, 1380, true)
	must(t, s.RaiseTo(bob, 300)) // by 175
	wantLimits(t, s, 475, 1380, true)
	must(t, s.Call(ann))

	wantLimits(t, s, 50, 1080, true) // a new round begins with the big blind
	wantCode(t, s.Call(bob), apperr.NothingToCall, nil)
	wantCode(t, s.RaiseTo(bob, 0), apperr.RaiseTooSmall, apperr.Params{"min": 50})
	must(t, s.RaiseTo(bob, 1000))
	wantLimits(t, s, 1080, 1080, true) // less than a full raise, but it is all that bob has
	must(t, s.RaiseTo(ann, 1080))
	wantTurn(t, s, bob, 3)
	if s.ToCall() != 80 {
		t.Errorf("to call: %d", s.ToCall())
	}
	wantLimits(t, s, 0, 0, false)
	wantCode(t, s.RaiseTo(bob, 1080), apperr.CannotRaise, nil)
	must(t, s.Call(bob))
	if loser, over := s.Result(); !over || loser != bob {
		t.Errorf("result = %q, %t", loser, over)
	}
	wantChips(t, s, allChips, 0, 0, 0, 0)
	wantTurn(t, s, "", 0)
	if len(s.LastHands) != 1 || s.LastHands[0].Pot != 2760 || len(s.LastHands[0].Board) != 5 {
		t.Errorf("last hands = %+v", s.LastHands)
	}
	wantCode(t, s.Fold(ann), apperr.WrongPhase, nil)
	wantLimits(t, s, 0, 0, false)
}

// Whoever has more chips keeps those that the opponent could not call.
func TestAllInOfTheShorterStack(t *testing.T) {
	s := position(1, 2000, 1000, annWins)
	s.Players[0].Hand, s.Players[1].Hand = s.Players[1].Hand, s.Players[0].Hand // now bob wins
	must(t, s.RaiseTo(ann, 1000))
	if _, over := s.Result(); over {
		t.Error("the game is over before the call")
	}
	must(t, s.Call(bob))
	if last := s.LastHands[0]; last.WinnerID != bob || last.Pot != 2000 {
		t.Errorf("last hand = %+v", last)
	}
	wantChips(t, s, 1000-20, 2000-10, 20, 10, 0)
}

func TestDividedPot(t *testing.T) {
	s := position(1, 1500, 1500, divided)
	must(t, s.RaiseTo(ann, 1500))
	must(t, s.Call(bob))
	if last := s.LastHands[0]; last.WinnerID != "" || last.Pot != allChips || len(last.Hands) != 2 {
		t.Errorf("last hand = %+v", last)
	}
	wantChips(t, s, 1480, 1490, 20, 10, 0)
}

// The big blind is larger than all the chips of one of the players.
func TestShortBlinds(t *testing.T) {
	t.Run("the dealer can only call", func(t *testing.T) {
		s := position(12, 40, 2960, annWins)
		wantTurn(t, s, ann, 0)
		wantLimits(t, s, 0, 0, false)
		must(t, s.Call(ann))
		if last := s.LastHands[0]; last.Pot != 80 || last.WinnerID != ann {
			t.Errorf("last hand = %+v", last)
		}
	})
	t.Run("the big blind is all in", func(t *testing.T) {
		s := position(12, 2960, 40, annWins)
		wantChips(t, s, 2935, 0, 25, 40, 0)
		wantTurn(t, s, ann, 0)
		wantLimits(t, s, 0, 0, false)
		must(t, s.Call(ann))
		if loser, over := s.Result(); !over || loser != bob {
			t.Errorf("result = %q, %t", loser, over)
		}
	})
	// Nobody has a choice, so the hand is played at once, and maybe the next ones too
	for _, stacks := range [][2]int{{25, 2975}, {2975, 25}, {5, 2995}, {2995, 5}} {
		several := false
		for range 100 {
			s := &State{Players: []Player{{ID: ann, Stack: stacks[0]}, {ID: bob, Stack: stacks[1]}}, DealerID: ann, Number: 11}
			s.deal()
			if len(s.LastHands) == 0 || s.LastHands[0].Number != 12 || s.LastHands[0].Pot != 2*min(stacks[0], stacks[1]) || len(s.LastHands[0].Hands) != 2 {
				t.Fatalf("%v: last hands = %+v", stacks, s.LastHands)
			}
			several = several || len(s.LastHands) > 1
		}
		if stacks[0]+stacks[1] == allChips && min(stacks[0], stacks[1]) == 5 && !several {
			t.Errorf("%v: never several hands", stacks)
		}
	}
}

// Whatever the players do, no chips appear or disappear, a refused move changes nothing, and every game ends.
func TestRandomGames(t *testing.T) {
	for range 300 {
		s, err := New([]string{ann, bob})
		must(t, err)
		folds := rand.IntN(2) == 0 // these players only fold, which is the slowest way to end
		for moves := 0; ; moves++ {
			data, err := json.Marshal(s)
			must(t, err)
			var restored State
			must(t, json.Unmarshal(data, &restored))
			if again, _ := json.Marshal(restored); string(again) != string(data) {
				t.Fatalf("%s is saved again as %s", data, again)
			}
			s = &restored // as the server does: every move loads the game
			chips := s.Pot
			for _, p := range s.Players {
				if p.Stack < 0 || p.Bet < 0 {
					t.Fatalf("negative chips: %s", data)
				}
				chips += p.Stack + p.Bet
			}
			if chips != allChips {
				t.Fatalf("%d chips: %s", chips, data)
			}
			if _, over := s.Result(); over {
				break
			}
			if moves > 5000 {
				t.Fatalf("the game does not end: %s", data)
			}
			player := s.CurrentPlayerID()
			if folds {
				must(t, s.Fold(player))
				continue
			}
			from, to, canRaise := s.RaiseLimits()
			switch move := rand.IntN(10); {
			case move == 0:
				err = s.Fold(player)
			case move < 3 && canRaise:
				err = s.RaiseTo(player, from+rand.IntN(to-from+1))
			case move < 4:
				if err := s.RaiseTo(player, to+1); err == nil {
					t.Fatalf("raised too much: %s", data)
				}
				if after, _ := json.Marshal(s); string(after) != string(data) {
					t.Fatalf("a refused move has changed %s to %s", data, after)
				}
			case s.ToCall() > 0:
				err = s.Call(player)
			default:
				err = s.Check(player)
			}
			must(t, err)
		}
	}
}

// Games in progress are stored under these names.
func TestSavedFormat(t *testing.T) {
	s := State{
		Players:  []Player{{ID: ann, Hand: []string{"AH", "AD"}, Stack: 1, Bet: 2, Acted: true}, {ID: bob}},
		DealerID: ann, Number: 3, ToMove: bob, Board: []string{"2D"}, Deck: []string{"3D"}, Pot: 4, Raise: 5,
		LastHands: []FinishedHand{{Number: 2, DealerID: bob, Board: []string{"4D"}, Pot: 6, WinnerID: ann, Hands: map[string][]string{ann: {"5D"}}}},
	}
	const want = `{"players":[{"id":"ann","hand":["AH","AD"],"stack":1,"bet":2,"acted":true},{"id":"bob","stack":0}],` +
		`"dealer_id":"ann","number":3,"to_move":"bob","board":["2D"],"deck":["3D"],"pot":4,"raise":5,` +
		`"last_hands":[{"number":2,"dealer_id":"bob","board":["4D"],"pot":6,"winner_id":"ann","hands":{"ann":["5D"]}}]}`
	data, err := json.Marshal(s)
	must(t, err)
	if string(data) != want {
		t.Errorf("saved as\n%s\nwant\n%s", data, want)
	}
}
